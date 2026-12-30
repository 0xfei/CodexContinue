package main

import (
	"context"
	"net"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestDeviceStatus(t *testing.T) {
	var d deviceStatus
	now := time.Date(2026, 1, 1, 15, 12, 0, 0, time.UTC)
	d.touch(now)
	if !strings.Contains(d.describe(now, chinese), "等待配对") {
		t.Fatal("premature grant")
	}
	d.activate(now, now.Add(30*time.Minute), permissions{})
	first := d.describe(now.Add(8*time.Second), chinese)
	if !regexp.MustCompile("^已授权设备  1 台\niPhone · [0-9A-F]{4}    近期活跃\n上次通信  8 秒前    授权至  15:42\n权限      只读$").MatchString(first) {
		t.Fatal(first)
	}
	if !strings.Contains(d.describe(now.Add(time.Minute), chinese), "暂未响应") {
		t.Fatal("quiet grant")
	}
	d.touch(now.Add(4*time.Minute))
	if d.describe(now.Add(4*time.Minute+8*time.Second), chinese) != first {
		t.Fatal("label/expiry changed after refresh")
	}
	d.touch(now.Add(31*time.Minute))
	if got := d.describe(now.Add(30*time.Minute), chinese); strings.Contains(got, "iPhone") || !strings.Contains(got, "0 台") {
		t.Fatal(got)
	}
	d.activate(now, now.Add(5*time.Minute), permissions{send: true})
	if !strings.Contains(d.describe(now, chinese), "可发送文字") {
		t.Fatal("permissions")
	}
}

func TestStatusControl(t *testing.T) {
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	dir, err := os.MkdirTemp("/tmp", "ct-view-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	addr := &net.UnixAddr{Name: dir + "/control", Net: "unix"}
	l, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var d deviceStatus
	go listen(l, cancel, &d)
	ask := func(op string) string {
		c, e := net.DialUnix("unix", nil, addr)
		if e != nil {
			t.Fatal(e)
		}
		var out strings.Builder
		if e = queryControl(c, op, &out); e != nil {
			t.Fatal(e)
		}
		return out.String()
	}
	if !strings.Contains(ask("status"), "等待配对") {
		t.Fatal("pending")
	}
	d.activate(time.Now().Add(-3*time.Minute), time.Now().Add(12*time.Minute), permissions{})
	if got := ask("status"); !strings.Contains(got, "暂未响应") || !strings.Contains(got, "权限      只读") || strings.Count(got, "\n") != 4 {
		t.Fatal(got)
	}
	if !strings.Contains(ask("status"), "暂未响应") {
		t.Fatal("status changed last activity")
	}
	t.Setenv("LC_ALL", "en_GB.UTF-8")
	if got := ask("status"); !strings.Contains(got, "No recent activity") || !strings.Contains(got, "Permissions   Read-only") || !strings.Contains(got, d.label) {
		t.Fatal(got)
	}
	t.Setenv("LC_ALL", "zh_HK")
	d.touch(time.Now())
	if got := ask("status"); !strings.Contains(got, "近期活跃") || ctx.Err() != nil {
		t.Fatal(got)
	}
	if !strings.Contains(ask("revoke"), "已请求停止共享") || ctx.Err() == nil {
		t.Fatal("revoke")
	}
}
