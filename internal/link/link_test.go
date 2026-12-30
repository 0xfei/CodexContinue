//go:build !localtest

package link

import (
	tc "github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"testing"
)

func TestProductionAddress(t *testing.T) {
	ci := tc.NewPrivateKey().Public
	ci.RegionID = 1
	if !ValidAddr(ci.Addr()) {
		t.Fatal("compact address rejected")
	}
	ci.RegionID = 0
	ci.Region = []*tailcfg.DERPRegion{{RegionID: 1, Nodes: []*tailcfg.DERPNode{{HostName: "example.invalid", RegionID: 1}}}}
	if ValidAddr(ci.Addr()) {
		t.Fatal("QR-supplied relay accepted")
	}
}
