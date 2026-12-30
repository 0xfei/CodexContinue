package main

import (
	"strings"
	"testing"
	"time"
)

func TestTerminalLanguage(t *testing.T) {
	for _, tc := range []struct {
		all, messages, lang string
		want                language
	}{
		{"", "", "", english},
		{"", "", "zh_CN.UTF-8", chinese},
		{"", "", "ZH-Hant-TW", chinese},
		{"", "zh_HK", "en_GB", chinese},
		{"zh_TW.UTF-8", "en_US", "C", chinese},
		{"C.UTF-8", "zh", "zh_CN", english},
		{"", "POSIX", "zh", english},
		{"", "", "zhang", english},
		{"", "", "fr_FR", english},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANG", tc.lang)
		if terminalLanguage() != tc.want {
			t.Fatalf("%+v", tc)
		}
	}
}

func TestDeviceLanguages(t *testing.T) {
	now := time.Date(2026, 1, 1, 15, 12, 0, 0, time.UTC)
	d := deviceStatus{}
	if got := d.describe(now, english); got != "Authorized devices  0\nWaiting to pair" {
		t.Fatal(got)
	}
	d.activate(now, now.Add(30*time.Minute), permissions{send: true, exec: true})
	en := d.describe(now.Add(8*time.Second), english)
	zh := d.describe(now.Add(8*time.Second), chinese)
	if !strings.Contains(en, "Recently active\nLast contact  8s ago    Expires  15:42\nPermissions   Can send messages, including read-only batch results") ||
		!strings.Contains(zh, "可发送文字，含只读批处理") || !strings.Contains(zh, d.label) || !strings.Contains(en, d.label) {
		t.Fatal(en, zh)
	}
	if !strings.Contains(d.describe(now.Add(time.Minute), english), "No recent activity") ||
		!strings.Contains(d.describe(now.Add(30*time.Minute), english), "Authorization expired") {
		t.Fatal("activity/expiry")
	}
}
