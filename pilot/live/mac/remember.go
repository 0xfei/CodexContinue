package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/link"
	store "continue.local/readout/internal/livegrant"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	tc "github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// Optional, local checkpoint key. Created only when a queue is persisted.
var loadOutbox func(*Gate)
var forgetOutbox func(*store.Store)

type identity struct {
	Access      *int `json:",omitempty"`
	Grant       w.Grant
	Scope       store.Scope
	Host        key.NodePrivate
	Phone       key.NodePublic
	Public      []byte
	QueueSecret []byte `json:",omitempty"`
}
type durable struct {
	label    string
	recordID string
	identity
	db                 *store.Store
	active             atomic.Bool
	pendingUntil       time.Time
	proof              w.Challenge
	operation, session string
	refreshed          bool
}
type enrollment struct {
	db     *store.Store
	scope  store.Scope
	region *tailcfg.DERPRegion
	server *tc.Server
	next   *Gate
}

func (s *Gate) generation() uint64 {
	if s.durable != nil {
		return s.durable.Grant.Generation
	}
	return 1
}

// The invitation listener never handles reads. Only a distinct long-lived
// listener receives the operation-key proof and issues an online session.
func (e *enrollment) offer(s *Gate) w.Response {
	if e.next == nil {
		var generation [4]byte
		rand.Read(generation[:])
		d := &durable{db: e.db, pendingUntil: time.Unix(s.invite.Expires, 0), identity: identity{
			Scope: e.scope, Host: key.NewNode(), Phone: s.candidate, Public: s.pub,
			Grant: w.Grant{BindingID: s.grantID, Generation: 1 + uint64(binary.BigEndian.Uint32(generation[:])), Scope: e.scope.Name()},
		}}
		next := d.gate(s.call, s.displayName)
		srv, err := next.listen(e.region, d.Host, tc.NewPresharedKey())
		if err != nil {
			return status("offline")
		}
		d.Grant.Address = compact(srv, e.region)
		if !link.ValidAddr(d.Grant.Address) {
			srv.Close()
			return status("offline")
		}
		e.server, e.next = srv, next
	}
	if e.next.durable.active.Load() {
		return status("expired")
	}
	grant := e.next.durable.Grant
	return w.Response{Status: "offered", Grant: &grant}
}
func (d *durable) gate(call func(event) ownerReply, name string) *Gate {
	s := &Gate{durable: d, displayName: name, call: call, candidate: d.Phone, pub: d.Public, quota: true, grantID: d.Grant.BindingID}
	return s
}

func (s *Gate) authorize(k key.NodePublic, q w.Request) (w.Response, bool) {
	d := s.durable
	if k != d.Phone || q.Token != "" || len(q.Public) != 0 || q.Op == "claim" || !d.Scope.Valid() {
		return status("denied"), true
	}
	if q.Op == "activate" || q.Op == "resume" {
		return s.challenge(q), true
	}
	if q.Remember != "" || !d.active.Load() || !s.paired || q.Session == "" || q.Session != d.session || !time.Now().Before(s.until) {
		return status("reconnect"), true
	}
	if q.Op == "revoke" {
		s.stopped = true
		s.resetSession()
		if d.db.Revoke() != nil {
			return status("storageFailed"), true
		}
		return status("revoked"), true
	}
	if !d.refreshed && q.Op != "read" {
		return status("reconnect"), true
	}
	return w.Response{}, false
}
func (s *Gate) resetSession() {
	s.slot = desktopSlot{}
	s.queues = false
	if s.stopped && s.next != nil {
		s.next.pause(s, true)
	}
	s.durable.session = ""
	s.durable.refreshed = false
	s.inputs = false
	s.paired = false
	s.offer = g.Offer{}
	s.pending = g.Action{}
}
func (s *Gate) challenge(q w.Request) w.Response {
	d := s.durable
	now := time.Now()
	if q.Remember != w.Remember || q.ID != s.grantID || q.Session != "" || q.Command != nil || len(q.Photo) > 0 ||
		(!d.active.Load() && (q.Op != "activate" || !now.Before(d.pendingUntil))) {
		return status("denied")
	}
	if len(q.Signature) == 0 {
		d.operation = q.Op
		d.proof = w.Challenge{Host: s.grantID, Nonce: pair.Random(24), Expires: now.Add(25 * time.Second).UnixMilli()}
		p := d.proof
		return w.Response{Status: "challenge", Proof: &p}
	}
	p, op := d.proof, d.operation
	d.proof = w.Challenge{}
	d.operation = ""
	if p.Nonce == "" || op != q.Op || p.Expires <= now.UnixMilli() {
		return status("denied")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), d.Public)
	digest := w.ResumeDigest(op, d.Grant, d.Phone, p)
	if err != nil || !ecdsa.VerifyASN1(pub, digest[:], q.Signature) {
		return status("denied")
	}
	s.resetSession()
	if !d.active.Load() {
		b, err := json.Marshal(d.identity)
		if err != nil {
			return status("storageFailed")
		}
		rec, e := d.db.Create(d.Scope, b)
		if e != nil {
			return status("storageFailed")
		}
		d.recordID = rec.ID
		d.label = rec.ID[:4]
		d.active.Store(true)
	}
	s.until = now.Add(30 * time.Minute)
	if s.call(event{Op: "lease", Value: d.label, Expires: s.until.UnixMilli()}).Status != "ok" {
		return status("offline")
	}
	s.paired = true
	d.session = pair.Random(24)
	return w.Response{Status: "active", Session: d.session, Until: s.until.UnixMilli()}
}
func (s *Gate) wait(srv *tc.Server) {
	startControl := localControl
	for {
		s.mu.Lock()
		if startControl != nil && !s.stopped && s.durable.active.Load() {
			go startControl(s)
			startControl = nil
		}
		done := s.stopped || (!s.durable.active.Load() && !time.Now().Before(s.durable.pendingUntil))
		if done {
			s.stopped = true
		}
		s.mu.Unlock()
		if done {
			// Let the peer receive the durable revoke acknowledgement before teardown.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.DrainTCP(ctx)
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
func restore(db *store.Store, scope store.Scope, call func(event) ownerReply) error {
	rec, err := db.Load()
	if err != nil || rec.Scope != scope {
		return store.ErrStore
	}
	d := &durable{db: db}
	if pair.Decode(rec.Payload, &d.identity) != nil || d.Scope != scope || d.Grant.Scope != scope.Name() || d.Grant.Generation == 0 ||
		len(d.Grant.BindingID) != 32 || d.Host.IsZero() || d.Phone.IsZero() || !link.ValidAddr(d.Grant.Address) {
		return store.ErrStore
	}
	if _, err = ecdsa.ParseUncompressedPublicKey(elliptic.P256(), d.Public); err != nil {
		return store.ErrStore
	}
	ci, err := tc.ParseAddr(d.Grant.Address)
	if err != nil || ci.ServerPublic.NodePublic != d.Host.Public() {
		return store.ErrStore
	}
	r, err := resolveRegion(ci.RegionID)
	if err != nil {
		return err
	}
	d.recordID = rec.ID
	d.label = rec.ID[:4]
	d.active.Store(true)
	s := d.gate(call, computerName())
	srv, err := s.listen(r, d.Host, ci.PresharedKey)
	if err != nil {
		return err
	}
	defer srv.Close()
	if compact(srv, r) != d.Grant.Address {
		return store.ErrStore
	}
	if loadOutbox != nil {
		loadOutbox(s)
	}
	expires := int64(0)
	if !s.until.IsZero() {
		expires = s.until.UnixMilli()
	}
	if call(event{Op: "restored", Value: d.label, Expires: expires}).Status != "ok" {
		return store.ErrStore
	}
	if resumed, ok := s.next.(interface{ resume(*Gate) }); ok {
		resumed.resume(s)
	}
	s.wait(srv)
	return nil
}

func runHost(args []string) error {
	mode := ""
	var db *store.Store
	var scope store.Scope
	if len(args) > 0 {
		if len(args) != 1 {
			return store.ErrStore
		}
		mode = args[0]
		var e error
		db, e = store.Open()
		if e != nil {
			return e
		}
		defer db.Close()
		switch mode {
		case "--forget":
			if forgetOutbox != nil {
				forgetOutbox(db)
			}
			return db.Revoke()
		case "--status":
			r, err := db.Info()
			if os.IsNotExist(err) {
				fmt.Println("empty")
				return nil
			}
			if err != nil {
				return err
			}
			fmt.Println(r.ID[:4])
			return nil
		case "--remember", "--resume":
			if runtime.GOOS == "linux" && json.Unmarshal([]byte(os.Getenv("CT_PROJECT_SCOPE")), &scope) != nil {
				return store.ErrStore
			}
			if !scope.Valid() {
				return store.ErrStore
			}
		default:
			return store.ErrStore
		}
	}
	writer, reader := json.NewEncoder(os.Stdout), json.NewDecoder(os.Stdin)
	var mu sync.Mutex
	call := func(ev event) ownerReply {
		mu.Lock()
		defer mu.Unlock()
		var response ownerReply
		if writer.Encode(ev) != nil || reader.Decode(&response) != nil {
			os.Exit(3)
		}
		return response
	}
	if mode == "--resume" {
		return restore(db, scope, call)
	}
	r, e := region()
	if e != nil {
		return e
	}
	s := &Gate{displayName: computerName(), grantID: pair.Random(16), until: time.Now().Add(30 * time.Minute), call: call}
	remember := ""
	if mode == "--remember" {
		if _, e = db.Info(); !os.IsNotExist(e) {
			return store.ErrStore
		}
		s.enrollment = &enrollment{db: db, scope: scope, region: r}
		remember = w.Remember
	}
	srv, e := s.listen(r, key.NewNode(), tc.NewPresharedKey())
	if e != nil {
		return e
	}
	defer func() {
		if srv != nil {
			srv.Close()
		}
	}()
	s.mu.Lock()
	s.invite = w.Invite{Address: compact(srv, r), Token: pair.Random(24), Expires: time.Now().Unix() + 120, Remember: remember}
	ok := link.ValidAddr(s.invite.Address) && call(event{Op: "qr", Value: s.invite.QR()}).Status == "ok"
	s.mu.Unlock()
	if !ok {
		return store.ErrStore
	}
	for {
		time.Sleep(250 * time.Millisecond)
		s.mu.Lock()
		done := s.stopped || time.Now().After(s.until) || ((!s.paired || s.enrollment != nil) && time.Now().Unix() >= s.invite.Expires)
		if s.enrollment != nil && s.enrollment.next != nil {
			next := s.enrollment.next
			if next.durable.active.Load() || done {
				s.stopped = true
				s.mu.Unlock()
				defer s.enrollment.server.Close()
				srv.Close()
				srv = nil
				next.wait(s.enrollment.server)
				return nil
			}
		}
		if done {
			s.stopped = true
		}
		s.mu.Unlock()
		if done {
			return nil
		}
	}
}
