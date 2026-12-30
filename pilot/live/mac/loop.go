//go:build localtest

package main

import (
	"crypto/tls"
	tc "github.com/tailscale/tailcat"
	"net"
	"net/http"
	"net/http/httptest"
	"tailscale.com/derp/derpserver"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

func region() (*tailcfg.DERPRegion, error) {
	d := derpserver.New(key.NewNode(), logger.Discard)
	s := httptest.NewUnstartedServer(derpserver.Handler(d))
	s.Config.ErrorLog = logger.StdLogger(logger.Discard)
	s.Config.TLSNextProto = make(map[string]func(*http.Server, *tls.Conn, http.Handler))
	s.StartTLS()
	return &tailcfg.DERPRegion{RegionID: 1, RegionCode: "lab", Nodes: []*tailcfg.DERPNode{{Name: "1a", RegionID: 1, HostName: "127.0.0.1", IPv4: "127.0.0.1", IPv6: "none", STUNPort: -1, DERPPort: s.Listener.Addr().(*net.TCPAddr).Port, InsecureForTests: true}}}, nil
}
func compact(s *tc.Server, _ *tailcfg.DERPRegion) tc.Addr { return s.TailcatAddr() }

func computerName() string { return "Fixture Mac" }
