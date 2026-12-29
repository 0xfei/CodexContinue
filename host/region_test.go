//go:build !localtest

package main

import (
	"context"
	"continue.local/readout/internal/link"
	"encoding/json"
	"net"
	"os"
	"testing"
	"time"

	tc "github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// This opt-in smoke test uses fresh keys and a fixed string, never Codex state.
func TestPublicLink(t *testing.T) {
	if os.Getenv("CC_PUBLIC_SMOKE") != "yes" {
		t.Skip("network test disabled")
	}
	link.PrivateLogs()
	r, e := region(0)
	if e != nil {
		t.Fatal(e)
	}
	phone := key.NewNode()
	s := &tc.Server{Region: r, Key: key.NewNode(), Logf: logger.Discard, AllowClient: func(k key.NodePublic) bool { return k == phone.Public() }}
	s.OnTCP = func(p uint16) func(net.Conn) {
		if p != link.Port {
			return nil
		}
		return func(c net.Conn) {
			defer c.Close()
			if read(c) == "check" {
				reply(c, link.Reply{Status: "ok"})
			}
		}
	}
	if e = s.Start(); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a := compact(s, r)
	if !link.ValidAddr(a) {
		t.Fatal("invalid region or address")
	}
	c := &tc.Client{Key: phone, Server: a, Logf: logger.Discard}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, e = c.Ping(ctx); e != nil {
		t.Fatal(e)
	}
	conn, e := c.DialTCPPort(ctx, link.Port)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(6 * time.Second))
	if e = json.NewEncoder(conn).Encode("check"); e != nil {
		t.Fatal(e)
	}
	var response link.Reply
	if e = json.NewDecoder(conn).Decode(&response); e != nil || response.Status != "ok" {
		t.Fatal("no reply", e)
	}
}
