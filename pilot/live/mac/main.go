// CodeTinue live host. One pinned device and one owner per grant.
package main

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/jpeg"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/link"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	tc "github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// Only queue-enabled Mac builds register the next-turn owner.
var newNextTurn func() nextTurnOwner

type nextTurnOwner interface {
	project(*Gate, ownerReply)
	target(*Gate, g.Action) *w.View
	apply(*Gate, g.Action, []byte) string
	receipt(string) string
	pause(*Gate, bool)
}
type queueTarget struct {
	Revision, Identity string
	Done               bool
}
type event struct {
	Background  bool   `json:",omitempty"`
	QueueScan   bool   `json:",omitempty"`
	QueueAccess int    `json:",omitempty"`
	QueueKey    string `json:",omitempty"`
	Op          string
	Value       string
	ID          string
	Revision    string
	Kind        g.Kind
	Text        string
	Expires     int64
	Photo       []byte         `json:",omitempty"`
	ActionRef   string         `json:",omitempty"`
	Selected    *desktopTarget `json:",omitempty"`
}
type ownerReply struct {
	Candidates []queueTarget
	Body       string
	Images     map[string][]byte
	Status     string
	View       *w.View
	Live       []desktopTarget // Local IPC only. Never copy into a wire response.
}
type desktopTarget struct{ Revision, Thread, Turn, Path, Cwd, Reviewer, Sandbox string }
type desktopSlot struct {
	target               desktopTarget
	pid                  int
	inode                uint64
	threadRef, actionRef string
}
type desktopConnection interface {
	close()
	submit(*Gate, event) string
}

// Only the Mac bundle provides access to the local Unix App Server.
var attachDesktop func(*Gate, ownerReply) desktopConnection
var localControl func(*Gate)

const (
	accessView = 1 << iota
	accessContinue
	accessDesktop
	accessAuto
)

func validAccess(n int) bool {
	return n == 0 || (n > 0 && n < 16 && n&accessView != 0 && (n&accessAuto == 0 || n&accessDesktop != 0))
}
func (s *Gate) rights() int {
	if s.durable == nil || s.durable.Access == nil {
		return accessView | accessContinue
	}
	n := *s.durable.Access
	if !validAccess(n) {
		return 0
	}
	return n
}

type Gate struct {
	next        nextTurnOwner
	queues      bool
	accessEpoch string
	slot        desktopSlot
	enrollment  *enrollment
	durable     *durable
	mu          sync.Mutex
	invite      w.Invite
	candidate   key.NodePublic
	pub         []byte
	paired      bool
	quota       bool
	inputs      bool
	stopped     bool
	until       time.Time
	grantID     string
	displayName string
	offer       g.Offer
	pending     g.Action
	call        func(event) ownerReply
}

func (s *Gate) allowed(k key.NodePublic) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.stopped && !k.IsZero() && (s.candidate.IsZero() || k == s.candidate)
}
func status(value string) w.Response { return w.Response{Status: value} }

const maxPhoto = 384 << 10

// Grow only when receiving an actual photo. Ordinary status polls stay small.
func readRequest(r io.Reader, limit int, req *w.Request) bool {
	line, err := bufio.NewReader(io.LimitReader(r, int64(limit+1))).ReadBytes('\n')
	if err != nil || len(line) < 2 || pair.Decode(line[:len(line)-1], req) != nil {
		return false
	}
	return len(line) <= 32769 || (req.Op == "commit" && len(req.Photo) > 0 && len(req.Photo) <= maxPhoto)
}

func validPhoto(data []byte, digest string) bool {
	if len(data) == 0 {
		return digest == ""
	}
	if len(data) > maxPhoto {
		return false
	}
	hash := sha256.Sum256(data)
	if digest != hex.EncodeToString(hash[:]) {
		return false
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1600 || cfg.Height > 1600 {
		return false
	}
	_, err = jpeg.Decode(bytes.NewReader(data))
	return err == nil
}
func (s *Gate) compatible(v *w.View, id string) {
	if !s.quota {
		v.Quota = nil
	}
	if len(id) >= 5 && id[:5] == "feed:" {
		return
	}
	v.Current = nil
	for i := range v.Rows {
		v.Rows[i].History = ""
		v.Rows[i].Updated = 0
		v.Rows[i].Videos = nil
	}
}
func (s *Gate) claim(k key.NodePublic, q w.Request) w.Response {
	if q.Remember != s.invite.Remember || q.Session != "" || (s.enrollment != nil && q.ID != "feed:quota") {
		return status("denied")
	}
	if q.Token != s.invite.Token || k.IsZero() || time.Now().Unix() >= s.invite.Expires {
		return status("expired")
	}
	if _, e := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), q.Public); e != nil {
		return status("denied")
	}
	if s.candidate.IsZero() {
		s.candidate = k
		s.quota = q.ID == "feed:quota"
		s.pub = bytes.Clone(q.Public)
		code := s.invite.Code(k, q.Public)
		go func() {
			// Only the already pinned candidate can poll while Mac is deciding.
			approved := s.call(event{Op: "compare", Value: code}).Status == "approved"
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.stopped || !approved || time.Now().Unix() >= s.invite.Expires {
				s.stopped = true
				return
			}
			s.paired = true
		}()
	}
	if k != s.candidate || !bytes.Equal(q.Public, s.pub) {
		return status("denied")
	}
	if !s.paired {
		return status("waiting")
	}
	if s.enrollment != nil {
		return s.enrollment.offer(s)
	}
	v := s.call(event{Op: "initial"})
	if v.Status != "ok" || v.View == nil {
		return status("offline")
	}
	v.View.BindingID = s.grantID
	v.View.Generation = s.generation()
	s.compatible(v.View, q.ID)
	return w.Response{Status: "paired", View: v.View}
}
func (s *Gate) handle(k key.NodePublic, q w.Request) w.Response {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || k.IsZero() {
		return status("denied")
	}
	if s.durable != nil {
		if r, done := s.authorize(k, q); done {
			return r
		}
	} else if s.enrollment != nil && q.Op != "claim" || s.enrollment == nil && (q.Session != "" || q.Remember != "") {
		return status("denied")
	}
	if !time.Now().Before(s.until) {
		return status("denied")
	}
	if q.Op == "revoke" && k == s.candidate {
		s.stopped = true
		return status("revoked")
	}
	if q.Op == "claim" {
		return s.claim(k, q)
	}
	if !s.paired || s.candidate != k || q.Token != "" || len(q.Public) != 0 {
		return status("denied")
	}
	if len(q.Photo) != 0 && q.Op != "commit" {
		return status("denied")
	}
	inputCode := ""
	if q.Op == "read" {
		switch {
		case q.ID == "feed:queue-1" && newNextTurn != nil && s.durable != nil:
			if s.next == nil {
				s.next = newNextTurn()
			}
			s.queues = true
			inputCode = "queue-1"
		case q.ID == "feed:input":
			s.queues = false
			inputCode = "input-1"
		}
	}
	access := s.rights()
	if access&accessView == 0 {
		if q.Op != "read" {
			return status("denied")
		}
		v := &w.View{Mode: "accessPaused", Phase: "feed", Until: s.until.UnixMilli(), Rows: []w.Row{}}
		v.BindingID, v.Generation, v.Revision = s.grantID, s.generation(), "paused"+s.accessEpoch
		r := w.Response{Status: "ok", View: v}
		if inputCode != "" {
			s.inputs = true
			r.Code = inputCode
		}
		return r
	}
	if (q.Op == "history" || q.Op == "block" || q.Op == "piece" || q.Op == "prefix" || q.Op == "clip" || q.Op == "cover" || q.Op == "tiny") && len(q.ID) >= 32 && len(q.ID) <= 40 {
		r := s.call(event{Op: q.Op, ID: q.ID})
		return w.Response{Status: r.Status, Body: r.Body, Images: r.Images}
	}
	if (q.Op == "result" || q.Op == "files" || q.Op == "source") && len(q.ID) == 32 {
		r := s.call(event{Op: q.Op, ID: q.ID})
		return w.Response{Status: r.Status, Body: r.Body}
	}
	if (q.Op == "thumbs" || q.Op == "preview") && len(q.ID) == 32 {
		r := s.call(event{Op: q.Op, ID: q.ID})
		return w.Response{Status: r.Status, Images: r.Images}
	}
	if q.Op == "receipt" && q.ID != "" && len(q.ID) <= 64 {
		if s.next != nil {
			if st := s.next.receipt(q.ID); st != "" {
				return status(st)
			}
		}
		return status(s.call(event{Op: "receipt", ID: q.ID}).Status)
	}
	if q.Op != "read" && q.Op != "prepare" && q.Op != "commit" {
		return status("denied")
	}
	read := event{Op: "read"}
	inputFeed := q.Op == "read" && (inputCode != "" || s.inputs && strings.HasPrefix(q.ID, "feed:"))
	steering := q.Op != "read" && s.inputs && q.Command != nil && q.Command.Kind == g.Steer
	if attachDesktop != nil && (inputFeed || steering) {
		read.Value = "input-1"
	}
	queueAction := q.Op != "read" && q.Command != nil && (q.Command.Kind == g.Queue || q.Command.Kind == g.Replace || q.Command.Kind == g.Cancel)
	if queueAction && (!s.queues || !s.inputs || s.next == nil || access&accessContinue == 0) {
		return status("denied")
	}
	read.QueueScan = s.queues && access&accessContinue != 0 && (inputFeed || queueAction)
	reply := s.call(read)
	v := reply.View
	if reply.Status != "ok" || v == nil {
		s.slot = desktopSlot{}
	}
	if read.QueueScan {
		s.next.project(s, reply)
	}
	if reply.Status == "readFailed" {
		s.pending = g.Action{}
		s.offer = g.Offer{}
		if q.Op == "read" {
			return status("readFailed")
		}
		return status("expired")
	}
	if reply.Status != "ok" || v == nil {
		return status("offline")
	}
	v.BindingID = s.grantID
	v.Generation = s.generation()
	if access&accessContinue == 0 {
		for i := range v.Rows {
			v.Rows[i].CanEdit = false
			v.Rows[i].Suggestion = ""
			v.Rows[i].ActionRef = ""
		}
		if v.Current != nil {
			v.Current.CanEdit = false
			v.Current.ActionRef = ""
		}
		if v.Phase == "approval" {
			v = &w.View{Target: v.Target, Phase: "feed", Rows: v.Rows, Until: v.Until, Quota: v.Quota}
		}
	}
	var desktop desktopConnection
	if read.Value == "input-1" {
		desktop = attachDesktop(s, reply)
		if desktop == nil {
			s.slot = desktopSlot{}
		} else {
			defer desktop.close()
		}
	}
	if q.Op == "read" {
		flags := s.accessEpoch
		if v.Current != nil && v.Current.Queue != nil {
			flags += ":" + v.Current.Queue.Revision
		}
		for _, row := range v.Rows {
			if row.Queue != nil {
				flags += ":" + row.Queue.Revision
			}
			if row.Job && row.Blocked != "" {
				flags += ":" + row.Revision + ":" + row.Blocked
			}
		}
		if flags != "" && v.Phase != "approval" {
			hash := sha256.Sum256([]byte(v.Revision + flags))
			v.Revision = hex.EncodeToString(hash[:])
		}
		if v.Phase != "approval" && v.Revision != "" && q.ID == "feed:"+v.Revision {
			return status("unchanged")
		}
		if s.durable != nil {
			s.durable.refreshed = true
		}
		s.compatible(v, q.ID)
		// Opt-in on a full read, after pairing only. Older clients still see
		// the original frame and older Macs return a view without Body.
		response := w.Response{Status: "ok", View: v}
		if inputCode != "" {
			s.inputs = true
			response.Code = inputCode
		}
		if s.quota && (q.ID == "feed:name" || inputCode != "") {
			response.Body = s.displayName
		}
		return response
	}
	if q.Command == nil {
		return status("denied")
	}
	a := *q.Command
	if queueAction {
		v = s.next.target(s, a)
		if v == nil {
			return status("expired")
		}
	} else if s.next != nil && s.next.receipt(a.CommandID) != "" {
		return status("expired")
	}
	if access&accessContinue == 0 && a.Kind == g.Steer && desktop == nil {
		return status("expired")
	}
	if access&accessContinue == 0 && a.Kind != g.Steer {
		return status("denied")
	}
	if a.ImageSHA256 != "" && (!s.inputs || (a.Kind != g.Text && a.Kind != g.Steer && a.Kind != g.Queue && a.Kind != g.Replace) || len(a.ImageSHA256) != 64) {
		return status("denied")
	}
	if a.Kind == g.Steer {
		r := v.Current
		if !s.inputs || v.Phase != "running" || r == nil || !r.Job || !r.CanEdit || r.Blocked != "" {
			return status("expired")
		}
		v = &w.View{Target: r.Target, ActionRef: r.ActionRef, Phase: "steer", Until: v.Until}
		v.BindingID = s.grantID
		v.Generation = s.generation()
	}
	if a.Kind == g.Text || a.Kind == g.Continue {
		for _, row := range v.Rows {
			if row.Revision == a.Revision && !row.Job && row.CanEdit && row.Blocked == "" {
				v = &w.View{Target: row.Target, ActionRef: row.ActionRef, Phase: "ready", Suggestion: row.Suggestion, CanEdit: true, Until: v.Until}
				v.BindingID = s.grantID
				v.Generation = s.generation()
				break
			}
		}
	}
	if a.Target != v.Target || a.ActionRef != v.ActionRef || len(a.CommandID) != 36 ||
		v.Until <= time.Now().UnixMilli() || a.BindingID == "" {
		return status("expired")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), s.pub)
	if err != nil {
		return status("denied")
	}
	live := g.Current{Target: v.Target, Host: "pilot", Owner: s.grantID, Slot: v.Revision, Connection: s.grantID, Online: true, OperationKey: pub}
	if s.durable != nil {
		live.Connection = s.durable.session
	}
	preview := ""
	live.SendImage = s.inputs
	switch v.Phase {
	case "next-turn":
		if !queueAction {
			return status("denied")
		}
		live.QueueAction = a.Kind
		live.ReadResult = true
		live.SendText = true
		preview = a.Text
		if a.Kind == g.Cancel {
			preview = "cancel"
		}
	case "steer":
		live.CanSteer = true
		preview = a.Text
	case "ready":
		live.Idle = true
		live.ReadResult = true
		live.ConfirmSuggestion = true
		live.SendText = v.CanEdit
		switch a.Kind {
		case g.Continue:
			preview = v.Suggestion
		case g.Text:
			if !v.CanEdit {
				return status("denied")
			}
			preview = a.Text
		default:
			return status("denied")
		}
	case "approval":
		if a.Kind != g.Allow && a.Kind != g.Decline {
			return status("denied")
		}
		live.ApproveOnce = true
		live.PendingRef = v.ActionRef
		live.CanAllow = v.Allow
		live.CanDecline = v.Scope != "accept"
		preview = v.Detail
	default:
		return status("expired")
	}
	if preview == "" && a.ImageSHA256 != "" {
		preview = "image:" + a.ImageSHA256
	}
	if preview == "" || len(preview) > 4096 {
		return status("denied")
	}
	if q.Op == "prepare" {
		ends := time.Now().Add(25 * time.Second)
		if ends.After(s.until) {
			ends = s.until
		}
		if ends.UnixMilli() > v.Until {
			ends = time.UnixMilli(v.Until)
		}
		s.pending = a
		s.offer = g.Offer{Target: v.Target, Host: live.Host, Owner: live.Owner, Connection: live.Connection, Slot: live.Slot,
			ActionRef: a.ActionRef, Challenge: pair.Random(24), Expires: ends, Preview: preview, Kind: a.Kind, RequestRef: live.PendingRef}
		return w.Response{Status: "sign", Proof: &w.Challenge{Nonce: s.offer.Challenge, Host: s.offer.Host, Expires: ends.UnixMilli(), Preview: preview}}
	}
	if a != s.pending || preview != s.offer.Preview || g.Check(time.Now(), live, s.offer, a, q.Signature) != nil {
		return status("expired")
	}
	if !validPhoto(q.Photo, a.ImageSHA256) {
		return status("denied")
	}
	exp := s.offer.Expires.UnixMilli()
	s.offer = g.Offer{}
	s.pending = g.Action{}
	if queueAction {
		return status(s.next.apply(s, a, q.Photo))
	}
	message := preview
	if a.ImageSHA256 != "" {
		message = a.Text
	}
	ev := event{Op: "submit", ID: a.CommandID, Revision: v.Revision, Kind: a.Kind,
		Text: message, Expires: exp, Photo: q.Photo, ActionRef: a.ActionRef}
	if desktop != nil && a.Kind == g.Steer {
		return status(desktop.submit(s, ev))
	}
	return status(s.call(ev).Status)
}
func (s *Gate) listen(r *tailcfg.DERPRegion, private key.NodePrivate, psk tc.PresharedKey) (*tc.Server, error) {
	srv := &tc.Server{Key: private, PresharedKey: psk, Region: r, Logf: logger.Discard, AllowClient: s.allowed}
	slots := make(chan struct{}, 6)
	srv.OnTCP = func(port uint16) func(net.Conn) {
		if port != w.Port {
			return nil
		}
		return func(c net.Conn) {
			defer c.Close()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				return
			}
			c.SetDeadline(time.Now().Add(12 * time.Second))
			k, ok := srv.PeerKey(c.RemoteAddr())
			var req w.Request
			limit := 32768
			s.mu.Lock()
			if s.paired && k == s.candidate && s.inputs {
				limit += maxPhoto * 4 / 3
			}
			s.mu.Unlock()
			if !ok || !readRequest(c, limit, &req) {
				return
			}
			result := s.handle(k, req)
			_ = json.NewEncoder(c).Encode(result)
		}
	}
	if e := srv.Start(); e != nil {
		return nil, e
	}
	return srv, nil
}

func main() {
	link.PrivateLogs()
	if runHost(os.Args[1:]) != nil {
		os.Exit(2)
	}
}
