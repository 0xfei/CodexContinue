# cc-live-4

按发布标签检出对应版本，再运行以下构建命令。`v0.1.0` 提供 Mac 构建 15 的安装包和 Linux 客户端源码。

Check out the matching tag before rebuilding a published artifact. Tag `v0.1.0` includes the Mac build 15 release and Linux sources. A build from main can differ from a previously published archive.

# 构建 Linux 客户端 · Build for Linux

[使用说明 / Setup](docs/linux.md)

开发者在仓库根目录使用 Go 1.27.5 和 Python 3.9+。首次构建需要下载 Go 模块。安装包包含两个静态 Linux 程序、说明和第三方声明，无需运行时 Python。用 `sh linux/build.sh amd64` 可只构建一种架构。

From the repository root, use Go 1.27.5 and Python 3.9+ to build both architectures. The first build needs module downloads. Packaging inventories the dependencies of both executables.

```sh
sh linux/build.sh
python3 -IB linux/source.py
```

输出位于 `dist/linux/`。Linux 专用源码 ZIP 按白名单生成，可解压到空目录重新运行相同构建命令。[隔离测试](linux/tests/README.md) 另用普通用户和仅回环的 Linux 环境。严禁分发 localtest 产物。

Outputs are in `dist/linux/`. Extract the Linux-only source ZIP into an empty directory to rebuild. Run the [integration lab](linux/tests/README.md) separately with a non-root user and loopback-only networking. Never ship localtest builds.

---

# 构建 CodeTinue 0.1.0 · Build the Mac app

普通用户可直接使用 [Mac 正式包](https://github.com/0xfei/CodexContinue/releases/tag/v0.1.0)。以下命令仅供开发者使用。Use an Apple silicon Mac with macOS 26+, Xcode, Go 1.27.5 and Python 3.9+. Start at the repository root. A clean temporary folder keeps this build separate from installed apps.

```sh
set -eu
work="$(mktemp -d)"
curl --fail --location --proto '=https' https://www.python.org/ftp/python/3.13.18/Python-3.13.18.tar.xz -o "$work/python.tar.xz"
sh pilot/live/desktop/runtime.sh "$work"
go test ./...
go vet ./...
python3 -IB pilot/live/desktop/test_gate.py
python3 -IB pilot/live/desktop/build.py "$work/output" --python-src "$work/Python-3.13.18"
python3 -IB pilot/live/desktop/test_index.py "$work/output/CodeTinue.app"
python3 -IB pilot/live/desktop/test_questions.py "$work/output/CodeTinue.app"
printf '%s\n' "$work/output/CodeTinue.app"
```

脚本核验 CPython 源包摘要，静态链接所需模块，生成品牌资源并编译 Mac 服务。首次构建要获取 Go 模块。构建只生成临时签名的本机应用，不安装或配对。不要关闭 Gatekeeper。正式包与本地构建的签名不同。

The runtime script checks the [official CPython source](https://www.python.org/downloads/release/python-31318/) digest before extraction. The build produces a locally signed app. It does not install or pair anything. Leave Gatekeeper enabled. Third-party notices are in `Contents/Resources/THIRD-PARTY-NOTICES.txt` and `PYTHON-LICENSE.txt`.

索引测试仅在临时目录中运行，使用合成会话和应用内的解释器，覆盖缺失的 WAL 辅助文件、锁竞争、权限错误、坏记录、空列表和读取恢复。测试不需要配对。

The index test runs a copy of the bundled service against a synthetic database in a temporary home. It does not pair or open your Codex database. The gate tests in `test_gate.py` use the same Mac source overlay as the app and run with the Go race detector. Never distribute a test build.

### Mac 构建 15 / Mac build 15

请使用上面的 `build.py` 构建 Mac 版。脚本依次应用[富文本补丁](pilot/live/desktop/rich.patch)、[配对与续接补丁](pilot/live/desktop/native.patch)和[问答补丁](pilot/live/desktop/questions.patch)，再通过 Go 的 `-overlay` 加载临时副本和[问答处理代码](pilot/live/desktop/questions.go.in)。无需手动打补丁。直接编译共享包会漏掉 Mac 功能。

Use `build.py` to include all Mac features. It applies the three patches above to temporary copies and adds the question handler through a Go overlay. The shared source files stay unchanged.

核对版本 / Verify the build

```sh
info="$work/output/CodeTinue.app/Contents/Info.plist"
test "$(plutil -extract CFBundleShortVersionString raw "$info")" = 0.1.0
test "$(plutil -extract CFBundleVersion raw "$info")" = 15
test "$(plutil -extract CodeTinueVersion raw "$info")" = 15
```

`test_questions.py` 使用构建产物中的服务脚本和合成问题，检查同名题目、电脑抢先回答、原轮结束、过期、权限和重复提交。无需配对。普通桌面独占会话仍需在电脑上回答。

`test_questions.py` runs the bundled scripts against synthetic questions. It checks question identity, answers submitted first on the computer, turn changes, expiry, permissions and duplicate replies. No pairing is required. Questions in desktop sessions without a shared connection must be answered on the computer.

## 界面语言验证 / Language checks

运行 `python3 -IB pilot/live/desktop/render.py "$work/screens" en zh-Hans zh-Hant fr`，在临时目录检查中英文窗口和英文回退。使用模拟设备，不改变系统语言。

The renderer uses a simulated device and per-process language settings. It does not start pairing or change your system preferences.
