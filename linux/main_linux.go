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

const version = "0.3.0-linux.4"

func usage() string {
	return tr(`CodeTinue · Linux
  codetinue doctor
  codetinue pair --project DIR [--allow-send] [--include-exec]
  codetinue status    查看已授权设备和上次通信时间
  codetinue revoke

默认仅共享指定目录最近 24 小时的进度和文字成果。Ctrl+C 停止共享。
--allow-send    允许向空闲会话发送指导，仅用于没有其他写入者的项目
--include-exec  同时显示该目录的批处理成果，批处理始终只读`, `CodeTinue · Linux
  codetinue doctor
  codetinue pair --project DIR [--allow-send] [--include-exec]
  codetinue status    Show authorized devices and last contact
  codetinue revoke

By default, share progress and text results from the last 24 hours in this project only. Press Ctrl+C to stop.
--allow-send    Send messages to idle threads. Use only when no other client is writing.
--include-exec  Include batch results in this directory. Batch jobs are always read-only.`)
}

type console interface {
	invite(string) error
	confirm(context.Context, string) bool
	active()
}
type terminal struct{ options }

func (t terminal) permission() permissions {
	return permissions{send: t.Send, exec: t.Exec}
}
func (t terminal) scope() string {
	return fmt.Sprintf(tr("%s · %s · 最长 30 分钟", "%s · %s · Up to 30 minutes"), strconv.QuoteToGraphic(t.Dir), t.permission().describe(terminalLanguage()))
}

func (terminal) invite(raw string) error {
	qr, e := qrcode.New(raw, qrcode.Low)
	if e != nil {
		return errors.New(tr("无法生成配对码", "Could not generate the pairing code."))
	}
	m := qr.Bitmap()
	w, h, e := term.GetSize(1)
	n := len(m)
	if e != nil || w < n+1 || h < (n+1)/2+4 {
		return fmt.Errorf(tr("请缩小终端字号或放大窗口至至少 %d 列、%d 行后重试", "Resize the terminal to at least %d columns and %d rows, then try again."), n+1, (n+1)/2+4)
	}
	var b strings.Builder
	b.WriteString(tr("\033[2J\033[H用 CodeTinue 扫码，2 分钟内核对确认码。\n", "\033[2J\033[HScan with CodeTinue and verify the code within 2 minutes.\n"))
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
	fmt.Printf(tr("\033[2J\033[H确认码  %s\n%s\n手机可查看并保存项目名、会话名、进度和文字成果。\n请核对两端完整确认码。相同请输后四位并回车，其他输入拒绝。\n", "\033[2J\033[HVerification code  %s\n%s\nYour phone can view and save project and thread names, progress and text results.\nCompare both full codes. If they match, enter the last four characters and press Enter. Any other input denies access.\n"), code, t.scope())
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
	fmt.Printf(tr("\033[2J\033[H已连接 · %s\n按 Ctrl+C 停止共享，另一终端运行 codetinue status 查看已授权设备，或运行 codetinue revoke 停止共享。\n", "\033[2J\033[HConnected · %s\nPress Ctrl+C to stop sharing. In another terminal, run codetinue status to see authorized devices or codetinue revoke to stop sharing.\n"), t.scope())
}

func runtimeDir() (string, error) {
	path := fmt.Sprintf("/tmp/codetinue-%d", os.Geteuid())
	if e := os.Mkdir(path, 0700); e != nil && !os.IsExist(e) {
		return "", e
	}
	f, e := os.Lstat(path)
	if e != nil || !f.IsDir() || f.Mode().Perm() != 0700 || int(f.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return "", errors.New(tr("运行目录权限不安全", "Unsafe permissions on the runtime directory."))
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
			if op == "status" {
				fmt.Println(tr("已授权设备  0 台", "Authorized devices  0"))
			}
			fmt.Println(tr("当前没有共享。", "No active sharing."))
			return nil
		}
		return e
	}
	err := queryControl(conn, op, os.Stdout)
	// An older sharing process knows only the original status command.
	// Retry the read once, never a revocation or a message.
	if op == "status" && terminalLanguage() == english && errors.Is(err, io.ErrUnexpectedEOF) {
		legacy, e := net.DialTimeout("unix", filepath.Join(dir, "control"), time.Second)
		if e != nil {
			return e
		}
		return requestControl(legacy, "status", os.Stdout)
	}
	return err
}
func helper() (string, error) {
	path, e := os.Executable()
	if e != nil {
		return "", e
	}
	path = filepath.Join(filepath.Dir(path), "codetinue-host")
	f, e := os.Lstat(path)
	if e != nil || !f.Mode().IsRegular() || f.Mode()&0111 == 0 || f.Mode()&0022 != 0 {
		return "", errors.New(tr("请将随包提供的 codetinue-host 与 codetinue 放在同一目录，且禁止其他用户修改", "Keep codetinue-host next to codetinue and prevent other users from modifying it."))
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
		return errors.New(tr("已有共享进程，请先运行 codetinue status", "Sharing is already running. Check codetinue status first."))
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
	var state deviceStatus
	go listen(l, cancel, &state)
	client, e := startRPC(ctx, o.Dir)
	if e != nil {
		return e
	}
	defer client.close()
	a := newGrant(o, client, dir)
	// Project reads start only after the terminal operator has approved the device.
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
				return errors.New(tr("Codex 连接已结束或需要本地审批，请在服务器上核对会话", "Codex disconnected or needs local approval. Check the thread on the server."))
			}
			if active || ctx.Err() != nil {
				return nil
			}
			return errors.New(tr("未能配对，二维码已过期或中继不可用", "Pairing failed. The QR code expired or the relay is unavailable."))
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
				return errors.New(tr("未授权", "Not authorized."))
			}
			if active {
				state.touch(time.Now())
			}
			r = a.handle(q)
		}
		if e = enc.Encode(r); e != nil {
			return e
		}
		if !active && q.Op == "initial" && r.Status == "ok" {
			active = true
			deadline.Stop()
			end, _ := ctx.Deadline()
			state.activate(time.Now(), end, terminal{o}.permission())
			ui.active()
		}
	}
}
func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage())
		return nil
	}
	if args[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	if os.Geteuid() == 0 {
		return errors.New(tr("请使用运行 Codex 的普通用户，勿使用 root", "Use the non-root account that runs Codex."))
	}
	switch args[0] {
	case "doctor":
		if _, e := helper(); e != nil {
			return e
		}
		if _, e := exec.LookPath("codex"); e != nil {
			return errors.New(tr("找不到 codex，请先安装并登录 Codex CLI", "Could not find codex. Install the Codex CLI and sign in first."))
		}
		fmt.Println(tr("已找到 Codex CLI 和通信组件。尚未检查登录和网络。", "Found the Codex CLI and the connection helper. Sign-in and network access have not been checked."))
		return nil
	case "status", "revoke":
		if len(args) != 1 {
			return errors.New(usage())
		}
		return control(args[0])
	case "pair":
	default:
		return errors.New(usage())
	}
	var o options
	f := flag.NewFlagSet("pair", flag.ContinueOnError)
	f.StringVar(&o.Dir, "project", "", tr("项目目录", "Project directory"))
	f.BoolVar(&o.Send, "allow-send", false, tr("允许发送文字", "Allow text messages"))
	f.BoolVar(&o.Exec, "include-exec", false, tr("包含批处理成果", "Include batch results"))
	f.SetOutput(io.Discard)
	if e := f.Parse(args[1:]); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			fmt.Println(usage())
			return nil
		}
		return errors.New(tr("配对参数无效。", "Invalid pairing arguments.") + "\n" + usage())
	}
	if o.Dir == "" || f.NArg() != 0 {
		return errors.New(usage())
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
		return errors.New(tr("请选择一个具体的项目目录", "Select a specific project directory."))
	}
	if !term.IsTerminal(0) || !term.IsTerminal(1) {
		return errors.New(tr("请在可信交互终端中直接配对，勿重定向或记录输出", "Pair in a trusted interactive terminal. Do not redirect or record the output."))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	fmt.Print(tr("\033[?1049h正在准备二维码…\n", "\033[?1049hPreparing the QR code…\n"))
	defer fmt.Print(tr("\033[0m\033[?1049l共享已停止。\n", "\033[0m\033[?1049lSharing stopped.\n"))
	return serve(ctx, o, terminal{o})
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
