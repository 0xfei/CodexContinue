# 构建 Linux 客户端 · Build for Linux

[预编译包和使用说明 / Prebuilt binaries and setup](docs/linux.md)

开发者在仓库根目录使用 Go 1.27.5 和 Python 3.9+。首次构建需要下载 Go 模块。安装包包含两个静态 Linux 程序、说明和第三方声明，无需运行时 Python。用 `sh linux/build.sh amd64` 可只构建一种架构。

From the repository root, use Go 1.27.5 and Python 3.9+ to build both architectures. The first build needs module downloads. Packaging inventories the dependencies of both executables.

```sh
sh linux/build.sh
python3 -IB linux/source.py
```

输出位于 `dist/linux/`。Linux 专用源码 ZIP 按白名单生成，可解压到空目录重新运行相同构建命令。[隔离测试](linux/tests/README.md) 另用普通用户和仅回环的 Linux 环境。严禁分发 localtest 产物。

Outputs are in `dist/linux/`. Extract the Linux-only source ZIP into an empty directory to rebuild. Run the [integration lab](linux/tests/README.md) separately with a non-root user and loopback-only networking. Never ship localtest builds.

---

# 构建 CodeTinue 0.3.0 · Build the Mac app

普通用户可直接使用 [Mac 预发布包](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.2)。以下命令仅供开发者使用。Use an Apple silicon Mac with macOS 26+, Xcode, Go 1.27.5 and Python 3.9+. Start at the repository root. A clean temporary folder keeps this build separate from installed apps.

```sh
set -eu
work="$(mktemp -d)"
curl --fail --location --proto '=https' https://www.python.org/ftp/python/3.13.18/Python-3.13.18.tar.xz -o "$work/python.tar.xz"
sh pilot/live/desktop/runtime.sh "$work"
go test ./...
go vet ./...
python3 -IB pilot/live/desktop/build.py "$work/output" --python-src "$work/Python-3.13.18"
printf '%s\n' "$work/output/CodeTinue.app"
```

脚本核验 CPython 源包摘要，静态链接所需模块，生成品牌资源并编译 Mac 服务。首次构建要获取 Go 模块。构建只生成临时签名的本机应用，不安装或配对。不要关闭 Gatekeeper。正式包与本地构建的签名不同。

The runtime script checks the [official CPython source](https://www.python.org/downloads/release/python-31318/) digest before extraction. The build produces a locally signed app. It does not install or pair anything. Leave Gatekeeper enabled. Third-party notices are in `Contents/Resources/THIRD-PARTY-NOTICES.txt` and `PYTHON-LICENSE.txt`.

## 旧版 cc-read-1 · Legacy only

下方脚本和 scripts/source.py 仅针对旧插件。构建 0.3.0 请使用上方命令。For 0.3.0 use the steps above.

# 独立桌面构建

本目录是独立 Go 模块，直接在本目录运行。构建机使用 Apple 芯片 macOS 26、Go 1.27.5、Xcode 和 Python 3。只需公开的 Go 模块，已有本地缓存时可设置 GOPROXY=off。无需手机源码、手机工具链、开发者签名凭据或在用设备。

```sh
bash scripts/build-mac.sh --app
python3 scripts/source.py
```

加上 `--app` 可同时得到 `dist/CodeTinue.app`，无需解压。若同名 App 已存在，构建会停止。省略该选项仍只生成原有的 ZIP 和审查材料。可将完整 App 拖入个人应用程序目录，再打开选择「安装或更新并连接」。构建和复制本身不修改 Codex 或启动服务。

插件版本来自 marketplace/plugins/codetinue/.codex-plugin/plugin.json。当前脚本仅接受内部 alpha 版本。改动程序或载荷后需递增版本，避免同版本不同内容。build 为可重建缓存，dist 生成含图形管理工具的本地 ZIP、独立源码 ZIP 与各自 SHA-256。不要从源码目录直接注册 marketplace。

脚本运行 go mod verify、go test、go vet，编译 Go 服务、Swift 管理器与确认框，生成图标和第三方声明，临时签名，按白名单验证解包后的目录、权限、签名、版本与 MCP 响应。声明脚本对比实际二进制模块和 host 依赖。文件级授权和内嵌资产尚待人工审核。

## 可选本地验收

先完成构建。以下命令仅用于本项目自己刚构建并校验过的本地包，需已有兼容 Codex CLI。CLI 测试在临时 HOME / CODEX_HOME 注册测试源，用替身处理 launchctl。服务测试在另一个临时目录运行无绑定的 serve，检查 Unix 套接字上返回的版本和禁用后的退出。不会加载真实数据或启动公共中继测试。

```sh
set -eu
version=$(plutil -extract version raw marketplace/plugins/codetinue/.codex-plugin/plugin.json)
tmp=$(mktemp -d)
ditto -x -k "dist/CodeTinue-$version-macos-arm64-local.zip" "$tmp"
sourceDir="$tmp/CodeTinue.app/Contents/Resources/marketplace"
CODETINUE_FIXTURE="$sourceDir" go test -count=1 ./host -run '^TestLocalPackageCLI$'
python3 scripts/check-service.py "$tmp/CodeTinue.app/Contents/Helpers/continue"
```

若要验证实际图形安装、登录生命周期、配对和真实停服，请使用独立 macOS 测试账户或虚拟机以及未绑定的测试设备。只改 HOME 无法隔离同一用户的 launchd。不要在工作账户中执行这些动作。

## 维护与验收

[数据与权限](PRIVACY.md) · [安全问题](SECURITY.md) · [贡献](CONTRIBUTING.md) · [版本检查](RELEASING.md)

构建同时在 dist 生成 host-inventory.json 后缀的审查文件，按实际链接模块列出包名、模块根目录及编译包上级目录的许可文件、内嵌资源相对路径和 SHA-256。不使用开发机绝对路径，不额外加入 App。仍需人工复核文件头和资源归属。
