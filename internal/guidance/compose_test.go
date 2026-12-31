//go:build macoverlay

package guidance

import (
	"encoding/hex"
	"testing"
	"time"
)

func TestComposeDigest(t *testing.T) {
	a := Action{Target: Target{BindingID: "binding", Generation: 7, ThreadRef: "thread", TurnRef: "turn", Revision: "revision"}, CommandID: "command", ActionRef: "action", Kind: Text, Text: "hello", Model: "actual-model", Effort: "high", ImageSHA256s: []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}
	o := Offer{Host: "host", Challenge: "challenge", Expires: time.UnixMilli(1900000000000), Preview: "hello"}
	original := Digest(o, a)
	t.Log(hex.EncodeToString(original[:]))
	b := a
	b.Model = "different"
	if original == Digest(o, b) {
		t.Fatal("unsigned model")
	}
	b = a
	b.Effort = "low"
	if original == Digest(o, b) {
		t.Fatal("unsigned effort")
	}
	b = a
	b.ImageSHA256s = []string{a.ImageSHA256s[1], a.ImageSHA256s[0]}
	if original == Digest(o, b) {
		t.Fatal("unsigned order")
	}
	b = a
	b.ImageSHA256s = b.ImageSHA256s[:1]
	if original == Digest(o, b) {
		t.Fatal("unsigned count")
	}
}
