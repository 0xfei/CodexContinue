package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/skip2/go-qrcode"
	"golang.org/x/term"
)

const version = "0.3.0-linux.1"
const usage = `CodeTinue · Linux
  codetinue doctor
  codetinue pair --project DIR [--allow-send] [--include-exec]
  codetinue status
  codetinue revoke

默认仅共享指定目录最近 24 小时的进度和文字成果。Ctrl+C 停止共享。
--allow-send    允许向空闲会话发送指导，仅用于没有其他写入者的项目
--include-exec  同时显示该目录的批处理成果，批处理始终只读`

type console interface {
	invite(string) error
	confirm(context.Context, string) bool
	active()
}
type terminal struct{ options }

func (t terminal) scope() string {
	mode := "只读"
	if t.Send {
		mode = "可发送文字"
	}
	if t.Exec {
		mode += "，含只读批处理"
	}
	return fmt.Sprintf("%s · %s · 最长 30 分钟", strconv.QuoteToGraphic(t.Dir), mode)
}

func (terminal) invite(raw string) error {
	qr, e := qrcode.New(raw, qrcode.Low)
	if e != nil {
		return errors.New("无法生成配对码")
	}
	m := qr.Bitmap()
	w, h, e := term.GetSize(1)
	n := len(m)
	if e != nil || w < n+1 || h < (n+1)/2+4 {
		return fmt.Errorf("请缩小终端字号或放大窗口至至少 %d 列、%d 行后重试", n+1, (n+1)/2+4)
	}
	var b strings.Builder
	b.WriteString("\033[2J\033[H用 CodeTinue 扫码，2 分钟内核对确认码。\n")
	for y := 0; y < n; y += 2 {
		b.WriteString("\033[30;107m")
		for x := 0; x < n; x++ {
			i := 0
			if m[y][x] {
				i++
			}
			if y+1 < n && m[y+1][x] {
				i += 2
			}
			b.WriteRune([]rune(" ▀▄█")[i])
		}
		b.WriteString("\033[0m\n")
	}
	_, e = fmt.Print(b.String())
	return e
}
func matches(code, s string) bool {
	return len(code) == 11 && code[6] == ' ' && strings.EqualFold(strings.TrimSpace(s), code[7:])
}
func (t terminal) confirm(ctx context.Context, code string) bool {
	fmt.Printf("\033[2J\033[H确认码  %s\n%s\n手机可查看并保存项目名、会话名、进度和文字成果。\n请核对两端完整确认码。相同请输后四位并回车，其他输入拒绝。\n", code, t.scope())
	result := make(chan bool, 1)
	go func() {
		s, e := bufio.NewReader(os.Stdin).ReadString('\n')
		result <- e == nil && matches(code, s)
	}()
	select {
	case <-ctx.Done():
		return false
	case yes := <-result:
		return yes
	}
}
func (t terminal) active() {
	fmt.Printf("\033[2J\033[H已连接 · %s\n按 Ctrl+C 停止共享，也可在另一终端运行 codetinue revoke。\n", t.scope())
}

func runtimeDir() (string, error) {
	path := fmt.Sprintf("/tmp/codetinue-%d", os.Geteuid())
	if e := os.Mkdir(path, 0700); e != nil && !os.IsExist(e) {
		return "", e
	}
	f, e := os.Lstat(path)
	if e != nil || !f.IsDir() || f.Mode().Perm() != 0700 || int(f.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return "", errors.New("运行目录权限不安全")
	}
	return path, nil
}
func control(op string) error {
	dir, e := runtimeDir()
	if e != nil {
		return e
	}
	conn, e := net.DialTimeout("unix", filepath.Join(dir, "control"), time.Second)
	if e != nil {
		if errors.Is(e, syscall.ENOENT) || errors.Is(e, syscall.ECONNREFUSED) {
			fmt.Println("当前没有共享。")
			return nil
		}
		return e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, e = fmt.Fprintln(conn, op); e != nil {
		return e
	}
	line, e := bufio.NewReader(io.LimitReader(conn, 512)).ReadString('\n')
	if e == nil {
		fmt.Print(line)
	}
	return e
}
func listen(l *net.UnixListener, cancel context.CancelFunc, status *atomic.Value) {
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
				fmt.Fprintln(c, status.Load())
			}
		}
		c.Close()
	}
}
func helper() (string, error) {
	path, e := os.Executable()
	if e != nil {
		return "", e
	}
	path = filepath.Join(filepath.Dir(path), "codetinue-host")
	f, e := os.Lstat(path)
	if e != nil || !f.Mode().IsRegular() || f.Mode()&0111 == 0 || f.Mode()&0022 != 0 {
		return "", errors.New("请将随包提供的 codetinue-host 与 codetinue 放在同一目录，且禁止其他用户修改")
	}
	return path, nil
}
func serve(parent context.Context, o options, ui console) error {
	path, e := helper()
	if e != nil {
		return e
	}
	base, e := runtimeDir()
	if e != nil {
		return e
	}
	lock, e := os.Open(base)
	if e != nil {
		return e
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return errors.New("已有共享进程，请先运行 codetinue status")
	}
	dir, e := os.MkdirTemp(base, "grant-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(base, "control")
	if e = os.Remove(sock); e != nil && !os.IsNotExist(e) {
		return e
	}
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if e != nil {
		return e
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(parent, 30*time.Minute)
	defer cancel()
	var state atomic.Value
	state.Store("等待配对")
	go listen(l, cancel, &state)
	client, e := startRPC(ctx, o.Dir)
	if e != nil {
		return e
	}
	defer client.close()
	a := newGrant(o, client, dir)
	if _, e = a.snapshot(); e != nil {
		return errors.New("无法读取项目，请核对 Codex CLI 版本和登录状态")
	}
	c := process(ctx, path)
	c.Dir = dir
	c.Env = childEnv()
	in, e := c.StdinPipe()
	if e != nil {
		return e
	}
	out, e := c.StdoutPipe()
	if e != nil {
		return e
	}
	if e = c.Start(); e != nil {
		return e
	}
	defer func() { cancel(); in.Close(); c.Wait() }()
	var failed atomic.Bool
	go func() {
		select {
		case <-ctx.Done():
		case <-client.done:
			if ctx.Err() == nil {
				failed.Store(true)
			}
			cancel()
		}
	}()
	deadline := time.AfterFunc(150*time.Second, cancel)
	defer deadline.Stop()
	enc, dec := json.NewEncoder(in), json.NewDecoder(out)
	approved, active := false, false
	for {
		var q event
		if dec.Decode(&q) != nil {
			if failed.Load() {
				return errors.New("Codex 连接已结束或需要本地审批，请在服务器上核对会话")
			}
			if active || ctx.Err() != nil {
				return nil
			}
			return errors.New("未能配对，二维码已过期或中继不可用")
		}
		var r reply
		switch q.Op {
		case "qr":
			if e = ui.invite(q.Value); e != nil {
				return e
			}
			r.Status = "ok"
		case "compare":
			if !ui.confirm(ctx, q.Value) || ctx.Err() != nil {
				return nil
			}
			approved = true
			r.Status = "approved"
		default:
			if !approved {
				return errors.New("未授权")
			}
			r = a.handle(q)
		}
		if e = enc.Encode(r); e != nil {
			return e
		}
		if !active && q.Op == "initial" && r.Status == "ok" {
			active = true
			deadline.Stop()
			state.Store("已连接，到期时间 " + a.end.Format("15:04:05"))
			ui.active()
		}
	}
}
func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage)
		return nil
	}
	if args[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	if os.Geteuid() == 0 {
		return errors.New("请使用运行 Codex 的普通用户，勿使用 root")
	}
	switch args[0] {
	case "doctor":
		if _, e := helper(); e != nil {
			return e
		}
		if _, e := exec.LookPath("codex"); e != nil {
			return errors.New("找不到 codex，请先安装并登录 Codex CLI")
		}
		fmt.Println("已找到 Codex CLI 和通信组件。尚未检查登录和网络。")
		return nil
	case "status", "revoke":
		if len(args) != 1 {
			return errors.New(usage)
		}
		return control(args[0])
	case "pair":
	default:
		return errors.New(usage)
	}
	var o options
	f := flag.NewFlagSet("pair", flag.ContinueOnError)
	f.StringVar(&o.Dir, "project", "", "项目目录")
	f.BoolVar(&o.Send, "allow-send", false, "允许发送文字")
	f.BoolVar(&o.Exec, "include-exec", false, "包含批处理成果")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if o.Dir == "" || f.NArg() != 0 {
		return errors.New(usage)
	}
	dir, e := filepath.Abs(o.Dir)
	if e != nil {
		return e
	}
	o.Dir, e = filepath.EvalSymlinks(dir)
	if e != nil {
		return e
	}
	info, e := os.Stat(o.Dir)
	if e != nil || !info.IsDir() || o.Dir == "/" {
		return errors.New("请选择一个具体的项目目录")
	}
	if !term.IsTerminal(0) || !term.IsTerminal(1) {
		return errors.New("请在可信交互终端中直接配对，勿重定向或记录输出")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	fmt.Print("\033[?1049h正在准备二维码…\n")
	defer fmt.Print("\033[0m\033[?1049l共享已停止。\n")
	return serve(ctx, o, terminal{o})
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
