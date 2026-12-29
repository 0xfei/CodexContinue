package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/BurntSushi/toml"
)

const marketName = "codetinue-local"
const pluginDir = "plugins/codetinue"
const catalog = ".agents/plugins/marketplace.json"

var payload = []string{".codex-plugin/plugin.json", ".mcp.json", "assets/icon.png", "bin/continue", "bin/Pair", "THIRD-PARTY-NOTICES.txt"}

type installation struct{ Version, Home, Cache, Digest string }

func installed() (installation, error) {
	var state installation
	b, e := os.ReadFile(file("install.json"))
	if e != nil {
		return state, e
	}
	e = json.Unmarshal(b, &state)
	return state, e
}
func (s installation) save() error {
	f, e := os.CreateTemp(file(""), ".install-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(s)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), file("install.json"))
}

// A user may have put other files in a formerly private source. Do not
// replace or delete that directory unless every entry belongs to our payload.
func ownedTree(root string) error {
	if absent(root) {
		return nil
	}
	allowed := map[string]bool{".": true}
	names := []string{catalog}
	for _, p := range payload {
		names = append(names, filepath.Join(pluginDir, p))
	}
	for _, name := range names {
		allowed[name] = false
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			allowed[dir] = true
		}
	}
	return filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		name, e := filepath.Rel(root, path)
		dir, found := allowed[name]
		if e != nil || !found || d.IsDir() != dir || (!dir && !d.Type().IsRegular()) {
			return errors.New("目录包含不属于本插件的内容，已停止")
		}
		return nil
	})
}

var missingCLI = errors.New("未找到 Codex。请先安装或更新带有插件功能的桌面客户端，再重新打开 CodeTinue。")

// Finder launches with a minimal PATH. Check the usual application folders
// without asking users to install a separate CLI or edit their shell profile.
func findCLI(dirs ...string) (string, error) {
	if path, e := exec.LookPath("codex"); e == nil && filepath.IsAbs(path) {
		return path, nil
	}
	for _, dir := range dirs {
		for _, name := range []string{
			"ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex",
			"Codex.app/Contents/Resources/codex",
		} {
			path := filepath.Join(dir, name)
			if f, e := os.Stat(path); e == nil && f.Mode().IsRegular() && f.Mode().Perm()&0111 != 0 {
				return path, nil
			}
		}
	}
	return "", missingCLI
}

func cli(args ...string) ([]byte, error) {
	path, e := findCLI("/Applications", filepath.Join(home(), "Applications"))
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, append(append([]string{"plugin"}, args...), "--json")...)
	cmd.Dir = file("")
	return cmd.Output()
}

var runCLI = cli

func codex(out any, args ...string) error {
	b, e := runCLI(args...)
	if errors.Is(e, missingCLI) {
		return e
	}
	if e != nil {
		return errors.New("无法完成 Codex 插件操作，请检查桌面客户端、版本和权限")
	}
	if json.Unmarshal(b, out) != nil {
		return errors.New("Codex 返回了不可识别的安装信息")
	}
	return nil
}

type status struct {
	Registered, Installed, Enabled bool
	Version                        string
}

func inspect() (status, error) {
	var s status
	var m struct {
		Marketplaces *[]struct {
			Name, Root        string
			MarketplaceSource struct{ SourceType, Source string }
		}
	}
	if e := codex(&m, "marketplace", "list"); e != nil {
		return s, e
	}
	if m.Marketplaces == nil {
		return s, errors.New("无法核实插件来源")
	}
	for _, r := range *m.Marketplaces {
		if r.Name != marketName {
			continue
		}
		if s.Registered || r.Root != file("marketplace") || r.MarketplaceSource.SourceType != "local" || r.MarketplaceSource.Source != r.Root {
			return s, errors.New("发现同名的其他插件源，已停止")
		}
		s.Registered = true
	}
	var l struct {
		Installed *[]struct {
			PluginID, Version string
			Enabled           *bool
			Source            struct{ Path string }
		}
	}
	if e := codex(&l, "list", "-m", marketName); e != nil {
		return s, e
	}
	if l.Installed == nil {
		return s, errors.New("无法核实插件状态")
	}
	for _, p := range *l.Installed {
		if !s.Registered || s.Installed || p.PluginID != plugin || p.Enabled == nil || p.Source.Path != file("marketplace/"+pluginDir) {
			return s, errors.New("插件来源或启用状态异常，已停止")
		}
		s.Installed = true
		s.Enabled = *p.Enabled
		s.Version = p.Version
	}
	return s, nil
}

func preflight(s status) error {
	var c struct {
		Plugins map[string]struct{ Enabled *bool }
	}
	f := filepath.Join(codexHome(), "config.toml")
	if !absent(f) {
		if _, e := toml.DecodeFile(f, &c); e != nil {
			return errors.New("无法确认用户配置，未启用插件")
		}
	}
	entry, exists := c.Plugins[plugin]
	if (exists && (entry.Enabled == nil || !*entry.Enabled)) || (s.Installed && (!s.Enabled || !exists)) {
		return errors.New("CodeTinue 已禁用或状态不明，已暂停更新。请在 Codex 主动启用后重试")
	}
	return nil
}

// The signed app keeps Mach-O code under Contents/Helpers. Only its resource
// template uses that layout. Staged and cached plugins always use bin/.
func payloadPath(dir, name string) string {
	if filepath.Dir(name) == "bin" {
		contents := filepath.Clean(filepath.Join(dir, "../../../.."))
		if filepath.Base(contents) == "Contents" && dir == filepath.Join(contents, "Resources/marketplace", pluginDir) {
			return filepath.Join(contents, "Helpers", filepath.Base(name))
		}
	}
	return filepath.Join(dir, name)
}

func digest(dir string) (string, error) {
	h := sha256.New()
	for _, name := range payload {
		p := payloadPath(dir, name)
		fi, e := os.Lstat(p)
		if e != nil || !fi.Mode().IsRegular() || (filepath.Dir(name) == "bin" && fi.Mode().Perm()&0100 == 0) {
			return "", errors.New("安装文件缺失或权限异常：" + name)
		}
		fmt.Fprintf(h, "%s:%d:", name, fi.Size())
		f, e := os.Open(p)
		if e != nil {
			return "", e
		}
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil {
			return "", e
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func verifyPayload(dir, want string) error {
	d, e := digest(dir)
	if e != nil {
		return e
	}
	if d != want {
		return errors.New("安装内容不一致，请使用完整安装包")
	}
	return nil
}

// Only copy the six runtime files and the single local catalog.
func stage(src, dst string) error {
	names := []string{catalog}
	for _, p := range payload {
		names = append(names, filepath.Join(pluginDir, p))
	}
	for _, name := range names {
		target := filepath.Join(dst, name)
		if e := os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		mode := os.FileMode(0600)
		if filepath.Dir(name) == pluginDir+"/bin" {
			mode = 0700
		}
		source := filepath.Join(src, name)
		if name != catalog {
			source = payloadPath(filepath.Join(src, pluginDir), name[len(pluginDir)+1:])
		}
		if e := copyFile(source, target, mode); e != nil {
			return e
		}
	}
	return nil
}

// Keep memory bounded even when copying the multi-megabyte service.
func copyFile(source, target string, mode os.FileMode) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

var alpha = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)-alpha\.([0-9]+)$`)

func newer(next, old string) bool {
	a, b := alpha.FindStringSubmatch(next), alpha.FindStringSubmatch(old)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i < len(a); i++ {
		x, e := strconv.Atoi(a[i])
		y, f := strconv.Atoi(b[i])
		if e != nil || f != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func install(source string) (err error) {
	root := file("marketplace")
	if !filepath.IsAbs(codexHome()) || !alpha.MatchString(version) {
		return errors.New("安装环境或版本无效")
	}
	d, e := digest(filepath.Join(source, pluginDir))
	if e != nil {
		return e
	}
	prev, e := installed()
	if e != nil && !os.IsNotExist(e) {
		return errors.New("无法读取上次安装信息")
	}
	if e == nil {
		if prev.Home != codexHome() {
			return errors.New("此插件已关联其他 Codex 数据目录")
		}
		if prev.Version == version && prev.Digest != d {
			return errors.New("同一版本内容不同，请使用新版本")
		}
		if prev.Version != version && !newer(version, prev.Version) {
			return errors.New("不允许覆盖较新的版本")
		}
	}
	before, e := inspect()
	if e != nil {
		return e
	}
	if e = preflight(before); e != nil {
		return e
	}
	if before.Installed && before.Version != version && !newer(version, before.Version) {
		return errors.New("已安装的版本较新或未知")
	}
	if !absent(root) {
		info, e := os.Lstat(root)
		if e != nil || !info.IsDir() || absent(file("owned")) {
			return errors.New("无法确认本地源归属")
		}
	}
	for _, dir := range []string{root, file("previous")} {
		if e = ownedTree(dir); e != nil {
			return e
		}
	}
	// Retrying after a cancelled scan should leave a healthy service running.
	// A missing file, changed catalog or interrupted upgrade still needs repair.
	if before.Installed && before.Version == version && prev.Version == version &&
		absent(file("paused")) && absent(file("previous")) &&
		filepath.Dir(prev.Cache) == filepath.Join(codexHome(), "plugins/cache", marketName, "codetinue") &&
		verifyPayload(filepath.Join(root, pluginDir), d) == nil && verifyPayload(prev.Cache, d) == nil {
		current, a := os.ReadFile(filepath.Join(root, catalog))
		want, b := os.ReadFile(filepath.Join(source, catalog))
		if a == nil && b == nil && bytes.Equal(current, want) {
			return nil
		}
	}
	tmp, e := os.MkdirTemp(file(""), ".staging-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	if e = stage(source, tmp); e != nil {
		return e
	}
	if e = verifyPayload(filepath.Join(tmp, pluginDir), d); e != nil {
		return e
	}
	if e = mark("paused"); e != nil {
		return e
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("共享已暂停，保留绑定。请重试安装：%w", err)
		}
	}()
	if e = stopJob(); e != nil {
		return e
	}
	if e = mark("owned"); e != nil {
		return e
	}
	// The recovery copy contains only the previous payload, never device.json.
	backup := file("previous")
	if !absent(root) {
		if !absent(backup) {
			if e = os.RemoveAll(backup); e != nil {
				return e
			}
		}
		if e = os.Rename(root, backup); e != nil {
			return e
		}
	}
	if e = os.Rename(tmp, root); e != nil {
		if !absent(backup) {
			_ = os.Rename(backup, root)
		}
		return e
	}
	if !before.Registered {
		var r struct{ MarketplaceName, InstalledRoot string }
		if e = codex(&r, "marketplace", "add", root); e != nil {
			return e
		}
		if r.MarketplaceName != marketName || r.InstalledRoot != root {
			return errors.New("注册来源不匹配")
		}
	}
	// A second check is necessary because plugin add turns a disabled entry on.
	current, e := inspect()
	if e != nil {
		return e
	}
	if !current.Registered || (before.Installed && !current.Installed) {
		return errors.New("安装状态已改变")
	}
	if e = preflight(current); e != nil {
		return e
	}
	var r struct{ PluginID, Version, InstalledPath string }
	if e = codex(&r, "add", plugin); e != nil {
		return e
	}
	if r.PluginID != plugin || r.Version != version || !filepath.IsAbs(r.InstalledPath) {
		return errors.New("安装版本或路径不匹配")
	}
	base := filepath.Join(codexHome(), "plugins/cache", marketName, "codetinue")
	if filepath.Dir(r.InstalledPath) != base {
		return errors.New("缓存路径不在预期目录")
	}
	if e = verifyPayload(r.InstalledPath, d); e != nil {
		return e
	}
	program := filepath.Join(r.InstalledPath, "bin/continue")
	got, err := exec.Command(program, "version").Output()
	if err != nil || string(got) != version+"\n" {
		return errors.New("缓存中的程序版本与清单不同")
	}
	after, e := inspect()
	if e != nil {
		return e
	}
	if !after.Installed || !after.Enabled || after.Version != version || !configured() {
		return errors.New("没有确认新版已启用")
	}
	if e = (installation{version, codexHome(), r.InstalledPath, d}).save(); e != nil {
		return e
	}
	if e = os.RemoveAll(backup); e != nil {
		return e
	}
	return discard(file("paused"))
}

func uninstall() error {
	if st, e := installed(); e == nil && st.Home != codexHome() {
		return errors.New("请从原 Codex 数据目录卸载")
	}
	s, e := inspect()
	if e != nil {
		return e
	}
	if absent(file("owned")) {
		if !s.Registered && !s.Installed && absent(file("marketplace")) {
			return nil
		}
		return errors.New("未确认本地源归属，保留文件")
	}
	for _, name := range []string{"marketplace", "previous"} {
		if e = ownedTree(file(name)); e != nil {
			return e
		}
	}
	var r map[string]any
	if s.Installed {
		if e = codex(&r, "remove", plugin); e != nil {
			return e
		}
	}
	if s.Registered {
		if e = codex(&r, "marketplace", "remove", marketName); e != nil {
			return e
		}
	}
	s, e = inspect()
	if e != nil {
		return e
	}
	if s.Registered || s.Installed {
		return errors.New("Codex 中仍有插件或来源")
	}
	for _, name := range []string{"marketplace", "previous"} {
		if e = os.RemoveAll(file(name)); e != nil {
			return e
		}
	}
	for _, name := range []string{"install.json", "paused", "owned"} {
		if e = discard(file(name)); e != nil {
			return e
		}
	}
	return nil
}
