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
	permission permissions
}

func (d *deviceStatus) activate(now, end time.Time, permission permissions) {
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

func (d *deviceStatus) describe(now time.Time, lang language) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.label == "" {
		return lang.text("已授权设备  0 台\n等待配对", "Authorized devices  0\nWaiting to pair")
	}
	if !now.Before(d.end) {
		return lang.text("已授权设备  0 台\n授权已到期", "Authorized devices  0\nAuthorization expired")
	}
	age := max(0, int(now.Sub(d.seen).Seconds()))
	state, elapsed := lang.text("近期活跃", "Recently active"), lang.text("刚刚", "Just now")
	if age >= 60 {
		state = lang.text("暂未响应", "No recent activity")
		elapsed = fmt.Sprintf(lang.text("%d 分钟前", "%dm ago"), age/60)
	} else if age > 0 {
		elapsed = fmt.Sprintf(lang.text("%d 秒前", "%ds ago"), age)
	}
	return strings.Join([]string{
		lang.text("已授权设备  1 台", "Authorized devices  1"),
		fmt.Sprintf("iPhone · %s    %s", d.label, state),
		fmt.Sprintf(lang.text("上次通信  %s    授权至  %s", "Last contact  %s    Expires  %s"), elapsed, d.end.Format("15:04")),
		lang.text("权限      ", "Permissions   ") + d.permission.describe(lang),
	}, "\n")
}

func queryControl(conn net.Conn, op string, dst io.Writer) error {
	// The querying SSH terminal may have a different locale from the grant owner.
	if op == "status" && terminalLanguage() == english {
		op = "status en"
	}
	return requestControl(conn, op, dst)
}
func requestControl(conn net.Conn, op string, dst io.Writer) error {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, e := fmt.Fprintln(conn, op); e != nil {
		return e
	}
	response, e := io.ReadAll(io.LimitReader(conn, 512))
	if e == nil {
		if len(response) == 0 {
			return io.ErrUnexpectedEOF
		}
		// Preserve the original revoke command, even with a previous server.
		if op == "revoke" && string(response) == revokeAck+"\n" {
			_, e = fmt.Fprintln(dst, tr(revokeAck, "Stop request sent."))
		} else {
			_, e = dst.Write(response)
		}
	}
	return e
}

const revokeAck = "已请求停止共享。"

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
				fmt.Fprintln(c, revokeAck)
			case "status\n":
				fmt.Fprintln(c, status.describe(time.Now(), chinese))
			case "status en\n":
				fmt.Fprintln(c, status.describe(time.Now(), english))
			}
		}
		c.Close()
	}
}
