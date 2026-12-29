//go:build !localtest

package link

import (
	"strings"
	"testing"
	"time"

	tc "github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

func TestProductionInvite(t *testing.T) {
	ci := tc.NewPrivateKey().Public
	ci.RegionID = 1
	invite := Invite{Address: ci.Addr(), Ticket: strings.Repeat("0", 48), Expires: time.Now().Unix() + 120}
	if !invite.Valid() {
		t.Fatal("compact invitation rejected")
	}
	a, b := key.NewNode(), key.NewNode()
	if Code(invite.Ticket, a.Public()) == Code(invite.Ticket, b.Public()) {
		t.Fatal("confirmation code not bound to phone")
	}
	invalid := invite
	invalid.Expires = time.Now().Unix()
	if invalid.Valid() {
		t.Fatal("expired invitation accepted")
	}
	invalid.Expires = time.Now().Unix() + 3600
	if invalid.Valid() {
		t.Fatal("long-lived invitation accepted")
	}
	ci.RegionID = 0
	ci.Region = []*tailcfg.DERPRegion{{RegionID: 1, Nodes: []*tailcfg.DERPNode{{HostName: "example.invalid", RegionID: 1}}}}
	if ValidAddr(ci.Addr()) {
		t.Fatal("QR-supplied relay accepted")
	}
}
