package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func isolate(t *testing.T) *bool {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("CODEX_HOME", filepath.Join(root, "测试 Codex"))
	for _, p := range []string{file(""), codexHome()} {
		if err = os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	oldCtl, oldCLI, oldVersion := ctl, runCLI, version
	t.Cleanup(func() { ctl, runCLI, version = oldCtl, oldCLI, oldVersion })
	active := false
	missing := exec.Command("/bin/sh", "-c", "exit 113").Run()
	ctl = func(args ...string) error {
		switch args[0] {
		case "print":
			if !active {
				return missing
			}
		case "bootout":
			active = false
		default:
			t.Fatal("unexpected launchd call", args[0])
		}
		return nil
	}
	runCLI = func(...string) ([]byte, error) { t.Fatal("unexpected CLI invocation"); return nil, nil }
	return &active
}
func write(t *testing.T, path, s string) {
	t.Helper()
	if e := os.WriteFile(path, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func readText(t *testing.T, path string) string {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestRevokeWithoutCodexOrCache(t *testing.T) {
	job := isolate(t)
	*job = true
	write(t, file("device.json"), "synthetic")
	for i := 0; i < 2; i++ {
		if e := manage("revoke"); e != nil {
			t.Fatal(e)
		}
		if *job || !absent(file("device.json")) || absent(file("revoked")) || enabled() {
			t.Fatal("not revoked")
		}
	}
}
func TestFinderCLI(t *testing.T) {
	isolate(t)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	dir := filepath.Join(home(), "Applications")
	for _, name := range []string{"ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex", "Codex.app/Contents/Resources/codex"} {
		path := filepath.Join(dir, name)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		write(t, path, "fixture")
		if _, e := findCLI(dir); !errors.Is(e, missingCLI) {
			t.Fatal("non-executable accepted", e)
		}
		if e := os.Chmod(path, 0700); e != nil {
			t.Fatal(e)
		}
		if got, e := findCLI(dir); e != nil || got != path {
			t.Fatal("bundled executable", got, e)
		}
		if e := os.Remove(path); e != nil {
			t.Fatal(e)
		}
	}
	runCLI = func(...string) ([]byte, error) { return nil, missingCLI }
	if _, e := inspect(); !errors.Is(e, missingCLI) || !absent(file("paused")) {
		t.Fatal("missing desktop client", e)
	}
}
func TestConnectLockDoesNotBlockRevoke(t *testing.T) {
	job := isolate(t)
	*job = true
	done, err := exclusive("connect.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	for _, action := range []string{"install", "pair"} {
		if err := manage(action); err == nil || !strings.Contains(err.Error(), "正在管理") {
			t.Fatal("duplicate request", action, err)
		}
	}
	if err := manage("revoke"); err != nil || *job || absent(file("revoked")) {
		t.Fatal("revoke blocked during connection", err)
	}
}
func TestUnconfirmedStopBlocksAndReports(t *testing.T) {
	isolate(t)
	write(t, file("device.json"), "fixture")
	ctl = func(...string) error { return errors.New("not available") }
	if manage("revoke") == nil || !absent(file("device.json")) || absent(file("revoked")) {
		t.Fatal("unexpected success")
	}
}
func TestGuardBeforeUpdate(t *testing.T) {
	isolate(t)
	f := filepath.Join(codexHome(), "config.toml")
	for _, s := range []string{"invalid [", "", "[plugins.\"" + plugin + "\"]\nenabled=false\n"} {
		write(t, f, s)
		if preflight(status{Installed: true, Enabled: true}) == nil {
			t.Fatal("unknown or disabled must stop")
		}
	}
	if !newer("0.2.0-alpha.10", "0.2.0-alpha.9") || newer("0.2.0-alpha.1", "0.2.0-alpha.2") {
		t.Fatal("version order")
	}
}
func TestStaleServiceAndPendingRevoke(t *testing.T) {
	isolate(t)
	version = "0.2.0-alpha.1"
	write(t, filepath.Join(codexHome(), "config.toml"), "[plugins.\""+plugin+"\"]\nenabled=true\n")
	state := installation{Version: version, Home: codexHome()}
	if e := state.save(); e != nil || !enabled() {
		t.Fatal(e)
	}
	version = "0.2.0-alpha.2"
	if enabled() {
		t.Fatal("stale program")
	}
	version = state.Version
	if e := manage("revoke"); e != nil {
		t.Fatal(e)
	}
	if new(server).save(Device{}) == nil || !absent(file("device.json")) {
		t.Fatal("late save survived revoke")
	}
}

// Real Codex CLI, synthetic user directory, no launchd job, no phone or relay.
// Set only to a clean, extracted local package's marketplace root.
var alphaField = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+-alpha\.[0-9]+`)

func TestLocalPackageCLI(t *testing.T) {
	src := os.Getenv("CODETINUE_FIXTURE")
	if src == "" {
		t.Skip("local package not supplied")
	}
	// Resolve the developer cache before masking HOME.
	for _, key := range []string{"GOPATH", "GOCACHE", "GOMODCACHE"} {
		value, e := exec.Command("go", "env", key).Output()
		if e != nil {
			t.Fatal(e)
		}
		t.Setenv(key, strings.TrimSpace(string(value)))
	}
	job := isolate(t)
	runCLI = cli
	original := readText(t, filepath.Join(src, pluginDir, ".codex-plugin/plugin.json"))
	version = "0.1.9-alpha.1"
	older := t.TempDir()
	if e := stage(src, older); e != nil {
		t.Fatal(e)
	}
	manifest := filepath.Join(older, pluginDir, ".codex-plugin/plugin.json")
	write(t, manifest, alphaField.ReplaceAllString(original, version))
	oldBinary := filepath.Join(older, pluginDir, "bin/continue")
	build := exec.Command("go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -X main.version="+version, "-o", oldBinary, ".")
	build.Env = append(os.Environ(), "GOPROXY=off")
	if b, e := build.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	config := filepath.Join(codexHome(), "config.toml")
	write(t, config, "[plugins.\"other@other\"]\nenabled = false\n")
	if e := install(older); e != nil {
		t.Fatal("first", e)
	}
	old, err := installed()
	if err != nil || old.Version != version || !enabled() {
		t.Fatal("first install state", err)
	}
	write(t, file("device.json"), "synthetic binding")
	saved := readText(t, config)
	disabled := strings.Replace(saved, "enabled = true", "enabled = false", 1)
	if saved == disabled {
		t.Fatal("fixture was not enabled")
	}
	write(t, config, disabled)
	*job = true
	version = alphaField.FindString(original)
	if e := install(src); e == nil || !strings.Contains(e.Error(), "禁用") {
		t.Fatal("disabled upgrade", e)
	}
	if readText(t, config) != disabled || !*job || !absent(file("paused")) {
		t.Fatal("mutated disabled installation")
	}
	write(t, config, saved)
	runCLI = func(args ...string) ([]byte, error) {
		if args[0] == "add" {
			return nil, errors.New("simulated CLI failure")
		}
		return cli(args...)
	}
	if e := install(src); e == nil || enabled() || *job || readText(t, file("device.json")) != "synthetic binding" {
		t.Fatal("failure should pause", e)
	}
	runCLI = cli
	if e := install(src); e != nil {
		t.Fatal("retry", e)
	}
	current, err := installed()
	if err != nil || current.Version != version || !enabled() || readText(t, file("device.json")) != "synthetic binding" {
		t.Fatal("upgrade state", err)
	}
	cmd := exec.Command(filepath.Join(current.Cache, "bin/continue"), "version")
	b, e := cmd.Output()
	if e != nil || strings.TrimSpace(string(b)) != version {
		t.Fatal("cached version", e)
	}
	if e = exec.Command("/usr/bin/codesign", "--verify", "--strict", filepath.Join(current.Cache, "bin/Pair")).Run(); e != nil {
		t.Fatal("helper signature", e)
	}
	*job = true
	if e = install(src); e != nil || !*job {
		t.Fatal("repeat install stopped a healthy service", e)
	}
	if e = os.Remove(file("marketplace/" + pluginDir + "/assets/icon.png")); e != nil {
		t.Fatal(e)
	}
	if e = install(src); e != nil || *job || verifyPayload(file("marketplace/"+pluginDir), current.Digest) != nil {
		t.Fatal("incomplete source was not repaired", e)
	}
	unexpected := file("marketplace/foreign.txt")
	write(t, unexpected, "keep")
	if e = install(src); e == nil || readText(t, unexpected) != "keep" {
		t.Fatal("foreign file was not protected")
	}
	if e = os.Remove(unexpected); e != nil {
		t.Fatal(e)
	}
	changed := t.TempDir()
	if e = stage(src, changed); e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(changed, pluginDir, "assets/icon.png"), "different")
	if e = install(changed); e == nil || !strings.Contains(e.Error(), "同一版本") {
		t.Fatal("same-version conflict", e)
	}
	version = old.Version
	if e = install(older); e == nil {
		t.Fatal("downgrade not blocked")
	}
	version = current.Version
	if e = manage("revoke"); e != nil || enabled() {
		t.Fatal(e)
	}
	if e = install(src); e != nil || enabled() || !absent(file("device.json")) {
		t.Fatal("install revived authorization", e)
	}
	for i := 0; i < 2; i++ {
		if e = manage("uninstall"); e != nil {
			t.Fatal(e)
		}
	}
	if !absent(file("marketplace")) || !absent(current.Cache) || !strings.Contains(readText(t, config), "other@other") {
		t.Fatal("cleanup")
	}
}
