//go:build localtest

package link

import tc "github.com/tailscale/tailcat"

func validRegion(ci tc.ConnInfo) bool {
	return len(ci.Region) == 1 && len(ci.Region[0].Nodes) == 1 && ci.Region[0].Nodes[0].HostName == "127.0.0.1"
}
