// CodeTinue pilot. One short-lived grant, one pinned device and one owner.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/json"
	"io"
	"net"
	"os"
	"sync"
	"time"

	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/link"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	tc "github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

type event struct {
	Op       string
	Value    string
	ID       string
	Revision string
	Kind     g.Kind
	Text     string
	Expires  int64
}
type ownerReply struct {
	Body   string
	Images map[string][]byte
	Status string
	View   *w.View
}
type Gate struct {
	mu          sync.Mutex
	invite      w.Invite
	candidate   key.NodePublic
	pub         []byte
	paired      bool
	quota       bool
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
	v := s.call(event{Op: "initial"})
	if v.Status != "ok" || v.View == nil {
		return status("offline")
	}
	v.View.BindingID = s.grantID
	v.View.Generation = 1
	s.compatible(v.View, q.ID)
	return w.Response{Status: "paired", View: v.View}
}
func (s *Gate) handle(k key.NodePublic, q w.Request) w.Response {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || !time.Now().Before(s.until) || k.IsZero() {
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
		return status(s.call(event{Op: "receipt", ID: q.ID}).Status)
	}
	if q.Op != "read" && q.Op != "prepare" && q.Op != "commit" {
		return status("denied")
	}
	reply := s.call(event{Op: "read"})
	v := reply.View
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
	v.Generation = 1
	if q.Op == "read" {
		if v.Phase != "approval" && v.Revision != "" && q.ID == "feed:"+v.Revision {
			return status("unchanged")
		}
		s.compatible(v, q.ID)
		// Opt-in on a full read, after pairing only. Older clients still see
		// the original frame and older Macs return a view without Body.
		response := w.Response{Status: "ok", View: v}
		if s.quota && q.ID == "feed:name" {
			response.Body = s.displayName
		}
		return response
	}
	if q.Command == nil {
		return status("denied")
	}
	a := *q.Command
	if a.Kind == g.Text || a.Kind == g.Continue {
		for _, row := range v.Rows {
			if row.Revision == a.Revision && !row.Job && row.CanEdit && row.Blocked == "" {
				v = &w.View{Target: row.Target, ActionRef: row.ActionRef, Phase: "ready", Suggestion: row.Suggestion, CanEdit: true, Until: v.Until}
				v.BindingID = s.grantID
				v.Generation = 1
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
	preview := ""
	switch v.Phase {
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
	exp := s.offer.Expires.UnixMilli()
	s.offer = g.Offer{}
	s.pending = g.Action{}
	return status(s.call(event{Op: "submit", ID: a.CommandID, Revision: v.Revision, Kind: a.Kind, Text: preview, Expires: exp}).Status)
}
func main() {
	link.PrivateLogs()
	r, e := region()
	if e != nil {
		os.Exit(2)
	}
	writer := json.NewEncoder(os.Stdout)
	reader := json.NewDecoder(os.Stdin)
	s := &Gate{displayName: computerName(), grantID: pair.Random(16), until: time.Now().Add(30 * time.Minute)}
	s.call = func(ev event) ownerReply {
		var response ownerReply
		if writer.Encode(ev) != nil || reader.Decode(&response) != nil {
			os.Exit(3)
		}
		return response
	}
	srv := &tc.Server{Key: key.NewNode(), Region: r, Logf: logger.Discard, AllowClient: s.allowed}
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
			if !ok || pair.ReadFrame(io.LimitReader(c, 32769), 32768, &req) != nil {
				return
			}
			result := s.handle(k, req)
			_ = json.NewEncoder(c).Encode(result)
		}
	}
	if srv.Start() != nil {
		os.Exit(2)
	}
	defer srv.Close()
	s.mu.Lock()
	s.invite = w.Invite{Address: compact(srv, r), Token: pair.Random(24), Expires: time.Now().Unix() + 120}
	if !link.ValidAddr(s.invite.Address) || s.call(event{Op: "qr", Value: s.invite.QR()}).Status != "ok" {
		os.Exit(2)
	}
	s.mu.Unlock()
	for {
		time.Sleep(500 * time.Millisecond)
		s.mu.Lock()
		done := s.stopped || time.Now().After(s.until) || (!s.paired && time.Now().Unix() >= s.invite.Expires)
		s.mu.Unlock()
		if done {
			return
		}
	}
}
