// The MCP transport never receives device keys, invitations or session data.
// Pair and revoke are local user actions available only in the Mac installer.
package main

import (
	"bufio"
	"context"
	"continue.local/readout/internal/link"

	"encoding/json"
	"encoding/xml"
	"fmt"
	"github.com/BurntSushi/toml"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const label = "local.codetinue.readonly"
const plugin = "codetinue@codetinue-local"

func home() string { h, _ := os.UserHomeDir(); return h }
func file(name string) string {
	return filepath.Join(home(), "Library", "Application Support", "CodeTinue", name)
}
func codexHome() string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		return dir
	}
	return filepath.Join(home(), ".codex")
}

var version = "dev"

func configured() bool {
	var c struct {
		Plugins map[string]struct{ Enabled bool }
	}
	_, e := toml.DecodeFile(filepath.Join(codexHome(), "config.toml"), &c)
	return e == nil && c.Plugins[plugin].Enabled
}
func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

var ctl = func(args ...string) error { return exec.Command("/bin/launchctl", args...).Run() }

func escape(v string) string { var b strings.Builder; xml.EscapeText(&b, []byte(v)); return b.String() }
func ensure() error {
	unlock, err := managementLock()
	if err != nil {
		return err
	}
	defer unlock()
	return ensureLocked()
}
func ensureLocked() error {
	if !enabled() {
		return fmt.Errorf("请先在 Codex 启用插件")
	}
	active, err := running()
	if err != nil {
		return err
	}
	if active {
		return ctl("kickstart", domain()+"/"+label)
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
 <key>Label</key><string>%s</string>
 <key>ProgramArguments</key><array><string>%s</string><string>serve</string></array>
 <key>EnvironmentVariables</key><dict><key>CODEX_HOME</key><string>%s</string><key>HOME</key><string>%s</string></dict>
 <key>RunAtLoad</key><true/><key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
 <key>ThrottleInterval</key><integer>5</integer></dict></plist>`, label, escape(exe), escape(codexHome()), escape(home()))
	f, e := os.CreateTemp(file(""), "service*.plist")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(plist)
	f.Close()
	if e != nil {
		return e
	}
	if ctl("bootstrap", domain(), f.Name()) != nil && ctl("print", domain()+"/"+label) != nil {
		return fmt.Errorf("无法启动用户级后台服务")
	}
	return nil
}
func request(op string) error {
	for i := 0; i < 50; i++ {
		c, e := net.DialTimeout("unix", file("control.sock"), time.Second)
		if e != nil {
			time.Sleep(120 * time.Millisecond)
			continue
		}
		defer c.Close()
		timeout := 165 * time.Second
		if op == "version" {
			timeout = 6 * time.Second
		}
		c.SetDeadline(time.Now().Add(timeout))
		fmt.Fprintln(c, op)
		b, e := io.ReadAll(io.LimitReader(c, 4096))
		if e != nil || len(b) == 0 {
			return fmt.Errorf("后台组件无响应")
		}
		if op == "version" {
			if string(b) != version {
				return fmt.Errorf("运行版本不匹配，请重新安装")
			}
			return nil
		}
		if string(b) != "ok" {
			return fmt.Errorf("%s", b)
		}
		return nil
	}
	return fmt.Errorf("后台组件未启动，请重新启用插件")
}
func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	path := file("control.sock")
	os.Remove(path)
	l, e := net.Listen("unix", path)
	if e != nil {
		return e
	}
	defer l.Close()
	s := new(server)
	defer s.stop()
	go func() {
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				l.Close()
				return
			case <-tick.C:
				if !enabled() {
					stop()
				}
			}
		}
	}()
	var retry time.Time
	for ctx.Err() == nil {
		if s.active == nil && time.Now().After(retry) {
			if _, err := os.Stat(file("device.json")); err == nil {
				_ = s.restore()
			}
			retry = time.Now().Add(15 * time.Second)
		}
		l.(*net.UnixListener).SetDeadline(time.Now().Add(time.Second))
		c, e := l.Accept()
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				continue
			}
			break
		}
		c.SetReadDeadline(time.Now().Add(time.Second))
		v, _ := bufio.NewReader(io.LimitReader(c, 32)).ReadString('\n')
		var err error
		switch strings.TrimSpace(v) {
		case "version":
			if !enabled() {
				err = fmt.Errorf("服务已停用")
			} else {
				fmt.Fprint(c, version)
				c.Close()
				continue
			}
		case "pair":
			if !enabled() {
				err = fmt.Errorf("请先在 Codex 启用插件")
			} else {
				// A disconnected requester must not leave an invitation open.
				pairCtx, cancel := context.WithCancel(ctx)
				c.SetReadDeadline(time.Time{})
				go func(conn net.Conn) {
					var b [1]byte
					conn.Read(b[:])
					cancel()
				}(c)
				err = s.pair(pairCtx)
				cancel()
			}
		default:
			err = fmt.Errorf("不支持此操作")
		}
		if err != nil {
			fmt.Fprint(c, err)
		} else {
			fmt.Fprint(c, "ok")
		}
		c.Close()
	}
	return nil
}
func mcp() {
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for {
		var q struct {
			Method string
			ID     json.RawMessage
			Params struct{ ProtocolVersion string }
		}
		if dec.Decode(&q) != nil {
			return
		}
		if q.Method == "notifications/initialized" {
			if _, e := os.Stat(file("device.json")); e == nil {
				_ = ensure()
			}
		}
		if q.ID == nil {
			continue
		}
		out := map[string]any{"jsonrpc": "2.0", "id": q.ID}
		switch q.Method {
		case "initialize":
			out["result"] = map[string]any{"protocolVersion": q.Params.ProtocolVersion, "capabilities": map[string]any{}, "serverInfo": map[string]string{"name": "codetinue", "version": version}}
		case "ping":
			out["result"] = struct{}{}
		case "tools/list":
			out["result"] = map[string]any{"tools": []string{}}
		default:
			out["error"] = map[string]any{"code": -32601, "message": "Method not found"}
		}
		if enc.Encode(out) != nil {
			return
		}
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	syscall.Umask(0077)
	link.PrivateLogs()
	if home() == "" || len(os.Args) != 2 {
		os.Exit(2)
	}
	if err := os.MkdirAll(file(""), 0700); err != nil {
		os.Exit(1)
	}
	if info, err := os.Lstat(file("")); err != nil || !info.IsDir() {
		os.Exit(1)
	}
	if err := os.Chmod(file(""), 0700); err != nil {
		os.Exit(1)
	}
	var e error
	switch os.Args[1] {
	case "serve":
		if enabled() {
			e = serve()
		}
	case "mcp":
		mcp()
	case "install", "uninstall", "revoke", "pair":
		e = manage(os.Args[1])
	case "start":
		e = ensure()
	default:
		os.Exit(2)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
