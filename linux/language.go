package main

import (
	"os"
	"strings"
)

type language int

const (
	english language = iota
	chinese
)

// LC_MESSAGES selects display text independently of numeric and time formats.
// Match the language component, not a prefix such as "zhang".
func terminalLanguage() language {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		name := strings.TrimSpace(os.Getenv(key))
		if name == "" {
			continue
		}
		if i := strings.IndexAny(name, "_-.@"); i >= 0 {
			name = name[:i]
		}
		if strings.EqualFold(name, "zh") {
			return chinese
		}
		return english
	}
	return english
}

func (lang language) text(zh, en string) string {
	if lang == chinese {
		return zh
	}
	return en
}

func tr(zh, en string) string { return terminalLanguage().text(zh, en) }

type permissions struct{ send, exec bool }

func (p permissions) describe(lang language) string {
	mode := lang.text("只读", "Read-only")
	if p.send {
		mode = lang.text("可发送文字", "Can send messages")
	}
	if p.exec {
		mode += lang.text("，含只读批处理", ", including read-only batch results")
	}
	return mode
}
