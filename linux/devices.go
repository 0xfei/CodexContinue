package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// The short reference is local to this authorization. It is not a pairing
// code, device identifier, or part of any key or token.
type deviceStatus struct {
	mu         sync.Mutex
	label      string
	seen, end  time.Time
	permission string
}

func (d *deviceStatus) activate(now, end time.Time, permission string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var id [2]byte
	rand.Read(id[:])
	d.label = fmt.Sprintf("%X", id)
	d.seen, d.end, d.permission = now, end, permission
}

func (d *deviceStatus) touch(now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.label != "" && now.Before(d.end) {
		d.seen = now
	}
}

func (d *deviceStatus) describe(now time.Time) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.label == "" {
		return "已授权设备  0 台\n等待配对"
	}
	if !now.Before(d.end) {
		return "已授权设备  0 台\n授权已到期"
	}
	age := max(0, int(now.Sub(d.seen).Seconds()))
	state, elapsed := "近期活跃", "刚刚"
	if age >= 60 {
		state = "暂未响应"
		elapsed = fmt.Sprintf("%d 分钟前", age/60)
	} else if age > 0 {
		elapsed = fmt.Sprintf("%d 秒前", age)
	}
	return strings.Join([]string{
		"已授权设备  1 台",
		fmt.Sprintf("iPhone · %s    %s", d.label, state),
		fmt.Sprintf("上次通信  %s    授权至  %s", elapsed, d.end.Format("15:04")),
		"权限      " + d.permission,
	}, "\n")
}

func queryControl(conn net.Conn, op string, dst io.Writer) error {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, e := fmt.Fprintln(conn, op); e != nil {
		return e
	}
	response, e := io.ReadAll(io.LimitReader(conn, 512))
	if e == nil {
		_, e = dst.Write(response)
	}
	return e
}
func listen(l *net.UnixListener, cancel context.CancelFunc, status *deviceStatus) {
	for {
		c, e := l.AcceptUnix()
		if e != nil {
			return
		}
		c.SetDeadline(time.Now().Add(time.Second))
		op, e := bufio.NewReader(io.LimitReader(c, 32)).ReadString('\n')
		if e == nil {
			switch op {
			case "revoke\n":
				cancel()
				fmt.Fprintln(c, "已请求停止共享。")
			case "status\n":
				fmt.Fprintln(c, status.describe(time.Now()))
			}
		}
		c.Close()
	}
}
