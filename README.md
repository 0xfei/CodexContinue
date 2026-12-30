# CodeTinue

**最简洁的移动端 Codex 远程管理工具**

**The simplest way to manage Codex sessions remotely from your iPhone.**

[简体中文](#zh) · [English](#en) · [Mac 下载 / Download](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip) · [Linux 下载 / Downloads](docs/linux.md)

<a id="zh"></a>

## 快速开始

用 iPhone 扫码连接 Mac 或 Linux 服务器，**看进度、读成果、在原会话里发消息**。Codex 继续在原来的设备上运行。

请先单独安装支持 `cc-live-4` 的 **CodeTinue iPhone App**，再选择下面一种连接方式。

### Mac

1. 登录 Codex 桌面客户端。[下载已公证的 Mac 版](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip)，解压后打开 **CodeTinue.app**，点「安装」。需要 Apple 芯片和 macOS 26 或更高版本。
2. 用 iPhone 扫码。核对两端确认码，一致后在 Mac 点「允许连接」。

Mac 会共享当前用户各项目中受支持的会话。点菜单栏的蜜蜂可重新扫码，点「卸载」可撤销连接。

### Linux 服务器

1. 通过 SSH 以普通用户身份登录服务器，确保 Codex CLI 已登录。[下载、校验并解压](docs/linux.md#zh)，在解压目录运行以下命令，将路径换成你的项目目录。

   ```sh
   ./codetinue pair --project "$HOME/my-project"
   ```

2. 用 iPhone 扫码。核对两端完整确认码后，在终端输入后四位。保持终端运行，按 `Ctrl+C` 停止共享。

Linux 默认只读。要发消息，请在配对命令末尾加 `--allow-send`。仅在可信且没有其他客户端同时写入的项目中启用。

**连接后**，在 iPhone 上打开任务查看进度和结果。等本轮结束，在可发送的会话里直接追问，例如「这次测试为什么失败？」

二维码 2 分钟内有效，每次共享最长 30 分钟。发送消息会使用原有 Codex 账户和额度。[隐私与权限](PRIVACY.md) · [安全说明](SECURITY.md)

---

<a id="en"></a>

## Quick start

Scan a QR code to connect to your Mac or Linux server. **Check progress, read results and reply in the same thread.** Codex keeps running on the original machine.

Install the separate **CodeTinue** iPhone app with `cc-live-4` support, then choose where Codex runs.

### Mac

1. Sign in to the Codex desktop app. [Download the notarized Mac app](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip), unzip it, open **CodeTinue.app** and click **安装** (Install). Requires Apple silicon and macOS 26 or later.
2. Scan with your iPhone. If both codes match, click **允许连接** (Allow connection) on the Mac.

Sharing covers eligible sessions across your Mac projects. Click the bee in the menu bar to pair again or choose **卸载** to revoke access.

### Linux server

1. Connect over SSH as a non-root user and sign in to the Codex CLI. [Download, verify and extract the archive](docs/linux.md). From the extracted directory, run this command with your project path.

   ```sh
   ./codetinue pair --project "$HOME/my-project"
   ```

2. Scan with your iPhone. Compare the full codes, then enter the last four characters in the terminal. Keep it open. Press `Ctrl+C` to stop sharing.

Linux is read-only by default. To send messages, add `--allow-send` to the pairing command. Enable it only for a trusted project with no other writers.

**Once connected**, open a task on your iPhone to follow progress and read the result. When the turn finishes, ask a follow-up in an eligible thread, such as “Why did this test fail?”

QR codes expire after two minutes. Sharing lasts up to 30 minutes. Messages use your existing Codex account and quota. [Privacy](PRIVACY.md) · [Security](SECURITY.md)

---

[Mac 预发布版 / Mac prerelease](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.3) · [Mac SHA-256](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip.sha256) · [Linux 预发布版 / Linux prerelease](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-linux.2)

[工作原理 / Architecture](docs/architecture.md) · [自行构建 / Build](BUILD.md) · [参与贡献 / Contributing](CONTRIBUTING.md)

独立项目，许可证尚未确定。 / Independent project. No project license has been selected.
