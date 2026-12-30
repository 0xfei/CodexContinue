// Private stdio connection owned by this grant. No remote address or RPC comes from the phone.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type object = map[string]any
type packet struct {
	ID                    json.RawMessage
	Method                string
	Params, Result, Error json.RawMessage
}
type rpc struct {
	ctx    context.Context
	cancel context.CancelFunc
	send   *json.Encoder
	next   int
	events chan packet
	done   chan struct{}
	notify func(packet)
}

func process(ctx context.Context, path string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, path, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	c.WaitDelay = time.Second
	return c
}
func startRPC(ctx context.Context, dir string) (*rpc, error) {
	exe, err := exec.LookPath("codex")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	c := process(ctx, exe, "app-server", "--listen", "stdio://")
	c.Dir = dir
	in, e := c.StdinPipe()
	if e != nil {
		cancel()
		return nil, e
	}
	out, e := c.StdoutPipe()
	if e != nil {
		cancel()
		return nil, e
	}
	if e = c.Start(); e != nil {
		cancel()
		return nil, e
	}
	r := &rpc{ctx: ctx, cancel: cancel, send: json.NewEncoder(in), events: make(chan packet, 64), done: make(chan struct{})}
	go func() {
		defer close(r.done)
		defer c.Wait()
		defer cancel()
		defer in.Close()
		scanner := bufio.NewScanner(out)
		scanner.Buffer(make([]byte, 65536), 16<<20)
		for scanner.Scan() {
			var p packet
			if json.Unmarshal(scanner.Bytes(), &p) != nil {
				return
			}
			// Unsupported server requests are never answered with an approval.
			if p.Method != "" && len(p.ID) > 0 {
				return
			}
			if p.Method != "" && p.Method != "turn/completed" && p.Method != "item/completed" {
				continue
			}
			select {
			case r.events <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	if r.call("initialize", object{"clientInfo": object{"name": "codetinue_linux", "version": version}, "capabilities": object{"experimentalApi": true}}, nil) != nil || r.send.Encode(object{"method": "initialized", "params": object{}}) != nil {
		cancel()
		return nil, errors.New(tr("无法初始化 Codex App Server", "Could not start the Codex App Server."))
	}
	return r, nil
}
func (r *rpc) close() { r.cancel(); <-r.done }

var errRPC = errors.New(tr("Codex 拒绝或未能完成请求", "Codex declined the request or could not complete it."))

func (r *rpc) call(method string, params object, out any) error {
	r.next++
	id := r.next
	deadline := time.AfterFunc(6*time.Second, r.cancel)
	defer deadline.Stop()
	if err := r.send.Encode(object{"id": id, "method": method, "params": params}); err != nil {
		return err
	}
	for {
		select {
		case <-r.ctx.Done():
			return io.EOF
		case p := <-r.events:
			if p.Method != "" {
				if r.notify != nil {
					r.notify(p)
				}
				continue
			}
			var got int
			if json.Unmarshal(p.ID, &got) != nil || got != id || len(p.Error) != 0 || len(p.Result) == 0 {
				return errRPC
			}
			if out == nil {
				return nil
			}
			return json.Unmarshal(p.Result, out)
		}
	}
}
func (r *rpc) drain() {
	for {
		select {
		case p := <-r.events:
			if r.notify != nil {
				r.notify(p)
			}
		default:
			return
		}
	}
}
func childEnv() []string {
	// The network helper needs no Codex account, cloud credentials or shell environment.
	var env []string
	for _, key := range []string{"HOME", "TMPDIR", "SSL_CERT_FILE", "SSL_CERT_DIR", "HTTPS_PROXY", "NO_PROXY"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	return env
}
