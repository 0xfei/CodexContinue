<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/bee-white.svg">
    <img src="docs/images/bee.svg" width="44" height="44" align="absmiddle" alt="">
  </picture>
  CodeTinue
</h1>

<p align="center">
  <strong>最简洁的移动端 Codex 远程管理工具</strong><br>
  The simplest way to manage Codex sessions remotely from your iPhone.
</p>

<p align="center">
  <a href="#zh">简体中文</a> · <a href="#en">English</a> ·
  <a href="https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip">Mac 下载 / Download</a> ·
  <a href="docs/linux.md">Linux 下载 / Downloads</a><br>
  <strong>iPhone</strong> 版计划近期上架 App Store，下载链接将在这里公布。<br>
  We plan to launch the iPhone app on the App Store soon. The download link will appear here.
</p>

<p align="center">
  <a href="docs/images/iphone-devices.png"><img src="docs/images/iphone-devices.png" width="28%" alt="管理设备和查看剩余额度 / Manage devices and check remaining quota"></a>
  &nbsp;
  <a href="docs/images/iphone-progress.png"><img src="docs/images/iphone-progress.png" width="28%" alt="跟进任务，在原会话里发消息 / Track progress and reply in the same thread"></a>
  &nbsp;
  <a href="docs/images/iphone-results.png"><img src="docs/images/iphone-results.png" width="28%" alt="查看已完成任务的文字、图片和视频 / Review results, images and videos"></a>
  <br>
  <sub>看进度、读成果、在原会话里追问 / Track progress, review results and reply in the same thread</sub><br>
  <sub>iPhone 模拟器 · 示例数据 / iOS Simulator · Sample data</sub>
</p>

<a id="zh"></a>

## 为什么选 CodeTinue？

**手机端通常不需要翻墙。** iPhone 连接你的 Mac 或 Linux 服务器，建立连接时需能访问中继服务。电脑仍需能正常使用 Codex。

相比 ChatGPT 和 Codex Remote，CodeTinue 更专注于帮你在手机上快速看完最新成果、决定下一步。

- **只看最新成果。** 进行中的任务单独显示，「最近完成」只列出每个会话的最新一轮成果，无需同步或翻阅完整聊天记录。
- **按需预览。** 长文先看摘要，点开读正文。Mac 上的图片按需缩放，视频分段加载，节省手机流量。Linux 目前提供文字成果。
- **跨网连接。** 连接建立后自动尝试直连，无法直连时走中继。切换 Wi‑Fi 和蜂窝网络后若同步超时，可点「重试」重新同步。

## 快速开始

用 iPhone 扫码连接 Mac 或 Linux 服务器，**看进度、读成果、在原会话里发消息**。Codex 继续在原来的设备上运行。

以下步骤需要支持 `cc-live-4` 的 **CodeTinue iPhone 测试版**。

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

## Why CodeTinue?

If you use ChatGPT or Codex Remote, CodeTinue gives you a focused way to catch up on the latest results and decide what to do next.

- **See what just finished.** Active tasks stay separate. Recently completed tasks show the latest result per thread. No need to sync or scroll through the entire conversation.
- **Load only what you need.** Tap a summary to read the full text. Macs resize images on demand and load videos in segments to save mobile data. Linux currently supports text results.
- **Stay connected across networks.** Once connected, CodeTinue tries a direct connection and uses a relay when needed. If a sync times out after switching between Wi-Fi and cellular, tap **Retry** to sync again.

## Quick start

Scan a QR code to connect to your Mac or Linux server. **Check progress, read results and reply in the same thread.** Codex keeps running on the original machine.

These steps require the **CodeTinue iPhone beta** with `cc-live-4` support.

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
