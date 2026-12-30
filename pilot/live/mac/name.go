//go:build !localtest

package main

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"
)

// Read only the system display name, never a DNS address or the login name.
// A missing name is not a reason to interrupt pairing or task refresh.
func computerName() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--get", "ComputerName").Output()
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(b))
	if len(name) > 512 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return ""
	}
	return name
}
