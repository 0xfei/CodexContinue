//go:build localtest

package main

import (
	"crypto/tls"
	tc "github.com/tailscale/tailcat"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"tailscale.com/derp/derpserver"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

func region() (*tailcfg.DERPRegion, error) {
	if port, err := strconv.Atoi(os.Getenv("CT_LOOP_PORT")); err == nil && port > 1024 && port < 65536 {
		return fixtureRegion(port), nil
	}
	d := derpserver.New(key.NewNode(), logger.Discard)
	s := httptest.NewUnstartedServer(derpserver.Handler(d))
	s.Config.ErrorLog = logger.StdLogger(logger.Discard)
	s.Config.TLSNextProto = make(map[string]func(*http.Server, *tls.Conn, http.Handler))
	s.StartTLS()
	return fixtureRegion(s.Listener.Addr().(*net.TCPAddr).Port), nil
}
func resolveRegion(_ tailcfg.DERPRegionID) (*tailcfg.DERPRegion, error) { return region() }
func fixtureRegion(port int) *tailcfg.DERPRegion {
	return &tailcfg.DERPRegion{RegionID: 1, RegionCode: "lab", Nodes: []*tailcfg.DERPNode{{Name: "1a", RegionID: 1, HostName: "127.0.0.1", IPv4: "127.0.0.1", IPv6: "none", STUNPort: -1, DERPPort: port, InsecureForTests: true}}}
}
func compact(s *tc.Server, _ *tailcfg.DERPRegion) tc.Addr { return s.TailcatAddr() }

func computerName() string { return "Fixture Mac" }
