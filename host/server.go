package main

import (
	"context"
	"continue.local/readout/internal/link"
	"continue.local/readout/internal/tasks"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	tc "github.com/tailscale/tailcat"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"time"
)

type Device struct {
	Key    key.NodePrivate
	PSK    tc.PresharedKey
	Phone  key.NodePublic
	Region tailcfg.DERPRegionID
}
type server struct {
	mu      sync.Mutex
	device  Device
	active  *tc.Server
	last    time.Time
	cache   link.Snapshot
	tracker tasks.Tracker
}

func (s *server) allowed(k key.NodePublic) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active != nil && !k.IsZero() && s.device.Phone == k
}
func read(c net.Conn) string {
	c.SetDeadline(time.Now().Add(6 * time.Second))
	var msg string
	if json.NewDecoder(io.LimitReader(c, 256)).Decode(&msg) != nil {
		return ""
	}
	return msg
}
func reply(c net.Conn, r link.Reply) { json.NewEncoder(c).Encode(r) }
func (s *server) start(d Device, r *tailcfg.DERPRegion) error {
	srv := &tc.Server{Key: d.Key, PresharedKey: d.PSK, Region: r, Logf: logger.Discard, AllowClient: s.allowed}
	srv.OnTCP = func(p uint16) func(net.Conn) {
		if p != link.Port {
			return nil
		}
		return func(c net.Conn) {
			defer c.Close()
			k, ok := srv.PeerKey(c.RemoteAddr())
			if !ok || read(c) != "snapshot" || !s.allowed(k) {
				return
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.active != srv || s.device.Phone != k || !enabled() {
				return
			}
			if time.Since(s.last) > 2*time.Second {
				host, _ := os.Hostname()
				name := strings.TrimSuffix(host, ".local")
				list, e := s.tracker.List(codexHome())
				s.cache = link.Snapshot{Machine: name, Tasks: list}
				if e != nil {
					s.cache.Error = e.Error()
					s.cache.Tasks = []link.Task{}
				}
				s.last = time.Now()
			}
			if enabled() {
				reply(c, link.Reply{Status: "ok", Data: &s.cache})
			}
		}
	}
	if e := srv.Start(); e != nil {
		return e
	}
	s.mu.Lock()
	s.device = d
	s.active = srv
	s.mu.Unlock()
	return nil
}
func (s *server) stop() {
	s.mu.Lock()
	srv := s.active
	s.active = nil
	s.device = Device{}
	s.cache = link.Snapshot{}
	s.last = time.Time{}
	s.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
}
func (s *server) restore() error {
	raw, e := os.ReadFile(file("device.json"))
	if e != nil {
		return e
	}
	var d Device
	if json.Unmarshal(raw, &d) != nil || d.Key.IsZero() || d.Phone.IsZero() || d.PSK.IsZero() {
		return errors.New("设备状态异常，请先解除连接")
	}
	r, e := region(d.Region)
	if e != nil {
		return e
	}
	return s.start(d, r)
}
func (s *server) save(d Device) error {
	b, e := json.Marshal(d)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(file(""), ".binding-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	if err := tmp.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	unlock, err := managementLock()
	if err != nil {
		return err
	}
	defer unlock()
	if !enabled() {
		return errors.New("授权已停止")
	}
	return os.Rename(tmp.Name(), file("device.json"))
}
func dialog(ctx context.Context, mode, value string) bool {
	exe, _ := os.Executable()
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(exe), "Pair"), mode)
	cmd.Stdin = strings.NewReader(value)
	return cmd.Run() == nil
}
func (s *server) pair(parent context.Context) error {
	if _, e := os.Stat(file("device.json")); !os.IsNotExist(e) {
		return errors.New("已有绑定，请先解除连接")
	}
	r, e := region(0)
	if e != nil {
		return errors.New("暂时无法访问 Tailcat 中继目录，请检查网络后重试")
	}
	ctx, cancel := context.WithTimeout(parent, 120*time.Second)
	defer cancel()
	ticket := make([]byte, 24)
	if _, e = rand.Read(ticket); e != nil {
		return e
	}
	inv := link.Invite{Ticket: hex.EncodeToString(ticket), Expires: time.Now().Unix() + 120}
	candidates := make(chan key.NodePublic, 1)
	delivered := make(chan struct{}, 1)
	var gate sync.Mutex
	var candidate key.NodePublic
	var address tc.Addr
	boot := &tc.Server{Key: key.NewNode(), Region: r, Logf: logger.Discard}
	boot.OnTCP = func(port uint16) func(net.Conn) {
		if port != link.Port {
			return nil
		}
		return func(c net.Conn) {
			defer c.Close()
			k, ok := boot.PeerKey(c.RemoteAddr())
			if !ok || k.IsZero() || read(c) != inv.Ticket {
				return
			}
			gate.Lock()
			defer gate.Unlock()
			if ctx.Err() != nil || !enabled() || time.Now().Unix() >= inv.Expires {
				return
			}
			if candidate.IsZero() {
				candidate = k
				candidates <- k
			}
			if k != candidate {
				reply(c, link.Reply{Status: "denied"})
				return
			}
			if address == "" {
				reply(c, link.Reply{Status: "waiting"})
				return
			}
			if json.NewEncoder(c).Encode(link.Reply{Status: "ok", Address: address}) == nil {
				select {
				case delivered <- struct{}{}:
				default:
				}
			}
		}
	}
	if e = boot.Start(); e != nil {
		return errors.New("配对服务无法启动")
	}
	defer boot.Close()
	inv.Address = compact(boot, r)
	if !inv.Valid() {
		return errors.New("无法生成配对码")
	}
	b, _ := json.Marshal(inv)
	phone, e := scan(ctx, link.Prefix+string(b), candidates)
	if e != nil {
		return e
	}
	if !enabled() || !dialog(ctx, "approve", link.Code(inv.Ticket, phone)) || ctx.Err() != nil {
		return errors.New("未确认绑定")
	}
	d := Device{Key: key.NewNode(), PSK: tc.NewPresharedKey(), Phone: phone, Region: r.RegionID}
	if e = s.start(d, r); e != nil {
		return errors.New("连接启动失败")
	}
	if e = s.save(d); e != nil {
		s.stop()
		return e
	}
	gate.Lock()
	address = compact(s.active, r)
	gate.Unlock()
	select {
	case <-delivered:
		time.Sleep(900 * time.Millisecond)
		return nil
	case <-ctx.Done():
		s.stop()
		os.Remove(file("device.json"))
		return errors.New("手机未领取绑定，请重新扫码")
	}
}

func scan(ctx context.Context, value string, candidates <-chan key.NodePublic) (key.NodePublic, error) {
	qrctx, hide := context.WithCancel(ctx)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		dialog(qrctx, "qr", value)
	}()
	var phone key.NodePublic
	select {
	case phone = <-candidates:
	case <-ctx.Done():
	case <-closed:
	}
	// Never overlap the invitation with the next dialog, even on cancellation.
	hide()
	<-closed
	if ctx.Err() != nil {
		return key.NodePublic{}, errors.New("配对已过期")
	}
	if phone.IsZero() {
		return key.NodePublic{}, errors.New("已取消配对")
	}
	return phone, nil
}
