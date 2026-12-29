package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// A stale MCP instance must never restart a replaced or revoked service.
func enabled() bool {
	if !configured() || !absent(file("paused")) || !absent(file("revoked")) {
		return false
	}
	state, err := installed()
	return err == nil && state.Version == version && state.Home == codexHome()
}

func absent(path string) bool { _, e := os.Lstat(path); return os.IsNotExist(e) }
func discard(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func mark(name string) error {
	f, err := os.OpenFile(file(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}
func managementLock() (func(), error) {
	return exclusive("management.lock")
}
func exclusive(name string) (func(), error) {
	f, err := os.OpenFile(file(name), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("正在管理插件，请稍后重试")
	}
	return func() { f.Close() }, nil
}

// Only a missing job in a known GUI domain counts as an already stopped job.
func running() (bool, error) {
	err := ctl("print", domain()+"/"+label)
	if err == nil {
		return true, nil
	}
	var status *exec.ExitError
	if errors.As(err, &status) && status.ExitCode() == 113 {
		return false, nil
	}
	return false, errors.New("无法核实用户服务状态")
}
func stopJob() error {
	on, e := running()
	if e != nil || !on {
		return e
	}
	_ = ctl("bootout", domain()+"/"+label)
	for i := 0; i < 50; i++ {
		if on, e = running(); e != nil || !on {
			return e
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("后台服务未确认停止")
}

func revoke() error {
	// This action must work from the standalone manager without Codex or its cache.
	block := mark("revoked")
	stop := stopJob()
	drop := discard(file("device.json"))
	if drop != nil || block != nil {
		return errors.New("无法确认本机授权已清除，请检查目录权限并重试")
	}
	if stop != nil {
		return fmt.Errorf("已删除本机授权，%w，请重试", stop)
	}
	if !absent(file("device.json")) {
		return errors.New("未能确认授权已删除，请重试")
	}
	return nil
}

func manage(action string) error {
	// Serialize the whole interactive flow, including the time spent scanning.
	// Revoke/uninstall and the service's save only need the short management lock.
	if action == "install" || action == "pair" {
		done, err := exclusive("connect.lock")
		if err != nil {
			return err
		}
		defer done()
	}
	unlock, e := managementLock()
	if e != nil {
		return e
	}
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	if action == "revoke" || action == "uninstall" {
		if e = revoke(); e != nil || action == "revoke" {
			return e
		}
		if e = uninstall(); e != nil {
			return fmt.Errorf("已撤销，卸载未完成：%w", e)
		}
		return nil
	}
	if action == "install" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		source := filepath.Join(filepath.Dir(exe), "../Resources/marketplace")
		if err = install(source); err != nil {
			return err
		}
	}
	if !configured() {
		return errors.New("请先在 Codex 启用 CodeTinue")
	}
	state, e := installed()
	if e != nil || state.Version != version || state.Home != codexHome() || !absent(file("paused")) {
		return errors.New("请先使用对应版本完成安装或修复")
	}
	// Check the installed helper before allowing a new invitation.
	program := filepath.Join(state.Cache, "bin", "continue")
	if e = verifyPayload(state.Cache, state.Digest); e != nil {
		return e
	}
	// Only an explicit pairing action may remove a revocation marker.
	pairing := absent(file("device.json"))
	if pairing {
		if !absent(file("revoked")) {
			if e = stopJob(); e != nil {
				return e
			}
			if e = discard(file("revoked")); e != nil {
				return e
			}
		}
	}
	if !enabled() {
		return errors.New("本机共享已暂停")
	}
	// Always launch from the installed, validated copy, never a disk image.
	unlock()
	unlock = nil
	if e = exec.Command(program, "start").Run(); e != nil {
		return errors.New("无法启动已安装组件，请检查启用状态")
	}
	if e = request("version"); e != nil {
		return e
	}
	if pairing {
		if e = request("pair"); e != nil {
			return e
		}
		fmt.Println("Mac 已允许连接，请在手机确认能成功刷新。若手机未保存，请撤销后重试。")
	} else {
		fmt.Println("已启动 CodeTinue " + version + "，保留原有授权。请在手机确认能刷新。")
	}
	return nil
}
