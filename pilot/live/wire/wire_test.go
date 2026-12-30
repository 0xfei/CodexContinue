//go:build !localtest

package wire

import (
	"strings"
	"testing"
	"time"

	tc "github.com/tailscale/tailcat"
	"tailscale.com/types/key"
)

func TestLiveInvitation(t *testing.T) {
	ci := tc.NewPrivateKey().Public
	ci.RegionID = 1
	now := time.Now().Unix()
	v := Invite{Address: ci.Addr(), Token: strings.Repeat("0", 48), Expires: now + 120}
	if parsed, ok := Parse(v.QR()); !ok || parsed != v || Prefix != "cc-live-4:" {
		t.Fatal("live invitation rejected")
	}
	for _, prefix := range []string{"cc-read-1:", "cc-read-2:", "cc-guide-3:", ""} {
		if _, ok := Parse(prefix + strings.TrimPrefix(v.QR(), Prefix)); ok {
			t.Fatal("unexpected protocol", prefix)
		}
	}
	a, b := key.NewNode(), key.NewNode()
	if v.Code(a.Public(), nil) == v.Code(b.Public(), nil) {
		t.Fatal("code not bound to device")
	}
	for _, expiry := range []int64{now, now + 3600} {
		v.Expires = expiry
		if _, ok := Parse(v.QR()); ok {
			t.Fatal("unexpected invitation lifetime")
		}
	}
}
