// Package link validates relay addresses for cc-live-4.
package link

import (
	tc "github.com/tailscale/tailcat"
	"tailscale.com/envknob"
	"tailscale.com/logtail"
)

func PrivateLogs() { envknob.SetNoLogsNoSupport(); logtail.Disable() }
func ValidAddr(a tc.Addr) bool {
	if len(a) > 1024 || len(a) < 32 {
		return false
	}
	ci, err := tc.ParseAddr(a)
	return err == nil && !ci.PresharedKey.IsZero() && !ci.ServerPublic.IsZero() && !ci.ServerDiscoPublic.IsZero() && validRegion(ci)
}
