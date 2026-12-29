//go:build !localtest

package link

import tc "github.com/tailscale/tailcat"

// Only use regions resolved via Tailcat's own directory. A QR can't specify a host or URL.
func validRegion(ci tc.ConnInfo) bool { return len(ci.Region) == 0 && ci.RegionID > 0 }
