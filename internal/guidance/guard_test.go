package guidance

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"
)

func fixture(t *testing.T, kind Kind) (time.Time, Current, Offer, Action, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1111111, 0)
	target := Target{"phone", 1, "thread", "turn", "rev"}
	o := Offer{Target: target, Host: "mac", Owner: "writer", Connection: "conn", Slot: "slot", ActionRef: "action",
		Challenge: "challenge", Expires: now.Add(30 * time.Second), Kind: kind, Preview: "按建议继续"}
	c := Current{Target: target, Host: o.Host, Owner: o.Owner, Connection: o.Connection, Slot: o.Slot, Online: true,
		OperationKey: &key.PublicKey}
	a := Action{Target: target, ActionRef: o.ActionRef, Kind: kind, CommandID: "cmd"}
	switch kind {
	case Allow, Decline:
		o.Preview = "允许本轮 · 在测试目录中写入"
		o.RequestRef = "original"
		c.PendingRef = o.RequestRef
		c.ApproveOnce = true
		c.CanAllow = true
		c.CanDecline = true
	case Continue:
		c.Idle = true
		c.ReadResult = true
		c.ConfirmSuggestion = true
	case Steer:
		c.CanSteer = true
		c.SendImage = true
		a.ImageSHA256 = "1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
		a.Text = "核对这张图"
		o.Preview = a.Text
	case Text:
		c.Idle = true
		c.ReadResult = true
		c.SendText = true
		a.Text = "只调整第二张图"
		o.Preview = a.Text
	}
	d := Digest(o, a)
	sig, err := ecdsa.SignASN1(rand.Reader, key, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return now, c, o, a, sig
}

func TestActionBinding(t *testing.T) {
	for _, kind := range []Kind{Continue, Text, Steer, Allow, Decline} {
		t.Run(string(kind), func(t *testing.T) {
			now, c, o, a, sig := fixture(t, kind)
			if err := Check(now, c, o, a, sig); err != nil {
				t.Fatal(err)
			}
			if Check(o.Expires, c, o, a, sig) == nil || Check(now, c, o, a, nil) == nil {
				t.Fatal("expiry or missing proof")
			}
			for name, edit := range map[string]func(*Current, *Offer, *Action){
				"offline":             func(c *Current, _ *Offer, _ *Action) { c.Online = false },
				"owner changed":       func(c *Current, _ *Offer, _ *Action) { c.Owner = "other" },
				"reconnected":         func(c *Current, _ *Offer, _ *Action) { c.Connection = "new" },
				"revoked":             func(c *Current, _ *Offer, _ *Action) { c.Generation++ },
				"updated":             func(c *Current, _ *Offer, _ *Action) { c.Revision = "next" },
				"other thread":        func(_ *Current, _ *Offer, a *Action) { a.ThreadRef = "other" },
				"other device":        func(_ *Current, _ *Offer, a *Action) { a.BindingID = "other" },
				"other turn":          func(_ *Current, _ *Offer, a *Action) { a.TurnRef = "other" },
				"wrong state":         func(c *Current, _ *Offer, _ *Action) { c.Idle = !c.Idle },
				"new command":         func(_ *Current, _ *Offer, a *Action) { a.CommandID = "again" },
				"changed preview":     func(_ *Current, o *Offer, _ *Action) { o.Preview += "!" },
				"changed photo":       func(_ *Current, _ *Offer, a *Action) { a.ImageSHA256 = "ab" },
				"changed instruction": func(_ *Current, _ *Offer, a *Action) { a.Text += "!" },
				"different pending":   func(c *Current, _ *Offer, _ *Action) { c.PendingRef = "new" },
				"new challenge":       func(_ *Current, o *Offer, _ *Action) { o.Challenge = "new" },
				"unknown":             func(_ *Current, _ *Offer, a *Action) { a.Kind = "cancel" },
				"wrong grant": func(c *Current, _ *Offer, _ *Action) {
					c.CanSteer = false
					c.SendText = kind != Text
					c.ConfirmSuggestion = kind != Continue
					c.ApproveOnce = false
				},
			} {
				cc, oo, aa := c, o, a
				edit(&cc, &oo, &aa)
				if Check(now, cc, oo, aa, sig) == nil {
					t.Errorf("accepted %s", name)
				}
			}
		})
	}
}

func TestApprovalHandledElsewhere(t *testing.T) {
	for _, kind := range []Kind{Allow, Decline} {
		now, c, o, a, sig := fixture(t, kind)
		c.PendingRef = ""
		if Check(now, c, o, a, sig) == nil {
			t.Error("request already resolved")
		}
		c.PendingRef = o.RequestRef
		c.CanAllow = kind != Allow
		c.CanDecline = kind != Decline
		if Check(now, c, o, a, sig) == nil {
			t.Error("decision not offered")
		}
	}
}
