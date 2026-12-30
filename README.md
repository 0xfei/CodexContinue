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

<a id="zh"></a>

## 为什么选 CodeTinue？ · [English](#en)

- **手机端通常不需要翻墙。** 扫码连接 Mac 或 Linux，优先直连，必要时走中继。
- **不用翻聊天记录。** 进行中和最近完成分开显示。看完最新成果，直接在原会话追问。
- **按需看成果。** 长文先看摘要。Mac 支持图片、音视频和文档下载，Linux 支持文字。
- **端到端加密。** 核码后才共享，随时可撤销。CodeTinue 不在云端保存任务或对话，手机可保留已同步内容。
- **无需额外登录。** iPhone、Mac 和 Linux 均无需登录 CodeTinue。电脑沿用已有的 Codex 登录，手机扫码核对即可。

<p align="center">
  <a href="docs/images/iphone-devices.png"><img src="docs/images/iphone-devices.png" width="17%" align="middle" alt="iPhone · 管理设备和查看剩余额度"></a>
  &nbsp;
  <a href="docs/images/iphone-progress.png"><img src="docs/images/iphone-progress.png" width="17%" align="middle" alt="iPhone · 跟进任务和回复"></a>
  &nbsp;
  <a href="docs/images/iphone-results.png"><img src="docs/images/iphone-results.png" width="17%" align="middle" alt="iPhone · 查看已完成成果"></a>
  &nbsp;
  <a href="docs/images/mac-devices.png"><img src="docs/images/mac-devices.png" width="38%" align="middle" alt="Mac · 已授权设备、长期授权和上次通信"></a>
  <br>
  <sub>iPhone 模拟器与 Mac · 示例数据 · 点击放大</sub>
</p>

**已授权设备**　Mac 点最右侧的「已授权设备」。Linux 在同一用户的另一个终端查看。

```console
$ ./codetinue status
已授权设备  1 台
iPhone · 7C3A    近期活跃
上次通信  8 秒前    授权至  15:42
权限      只读
```

<sub>编号仅用于本次授权。近期活跃表示过去 60 秒内有通信。</sub>

## 安装与使用

Mac 启动时跟随系统偏好语言，Linux 跟随当前终端。中文环境显示简体中文，其他语言默认显示英文。

**iPhone** 版计划近期上架 App Store，下载链接将在这里公布。目前需使用支持 `cc-live-4` 的测试版。

### Mac

1. 在 Apple 芯片 Mac（macOS 26+）登录 Codex 桌面端。[下载已公证的 Mac 版](https://github.com/0xfei/CodexContinue/releases/download/v0.1.0/CodeTinue-0.1.0-macos-arm64-notarized.zip)，解压后打开 App，点「安装」。
2. 用 iPhone 扫码，核对两端确认码并点「允许连接」。默认长期配对，登录后自动恢复。临时使用可按住 Option 点「安装」。
3. 点菜单栏蜜蜂，在「授权选项」管理权限，在「已授权设备」撤销。共享范围覆盖当前用户各项目中受支持的会话。

### Linux

1. 通过 SSH 以已登录 Codex CLI 的普通用户连接服务器。[从源码构建、校验并解压](docs/linux.md#zh)，在解压目录运行以下命令，换成你的项目路径。

   ```sh
   ./codetinue pair --project "$HOME/my-project"
   ```

2. 扫码核对完整确认码，在终端输入后四位。保持终端运行，按 `Ctrl+C` 停止共享。

仅共享指定项目，默认只读。要发消息，加 `--allow-send`，仅限可信且没有其他客户端同时写入的项目。

**如何使用**　打开任务看进度或追问。长期配对的 Mac 支持在兼容的 iPhone 上排队发送文字或图片。看到 Mac 确认入队后，手机可离线。本轮正常结束后，Mac 会在原会话尝试发送一次。需要立即插入时，须能直连原会话并另行授权。二维码有效期 2 分钟，Mac 临时连接和 Linux最长连接 30 分钟。

**隐私与连接**　电脑需能使用 Codex，首次连接需能访问中继。中继可见 IP、时间和流量大小。切网超时可点「重试」。撤销不会删除手机已保存的副本。[隐私](PRIVACY.md) · [安全](SECURITY.md)

---

<a id="en"></a>

## Why CodeTinue? · [简体中文](#zh)

- **Scan to connect to Mac or Linux.** Devices connect directly when possible and use a relay when needed.
- **Skip the chat history.** See active tasks and the latest result per thread, then reply in place.
- **Preview results.** Start with text summaries. Mac supports image, audio, video and document downloads. Linux supports text.
- **End-to-end encryption.** Verify codes before sharing. Revoke anytime. CodeTinue stores no tasks or chats in the cloud. Your phone can keep synced copies.
- **No extra sign-in.** No CodeTinue login on iPhone, Mac or Linux. Scan and verify on your phone. Your computer uses its existing Codex sign-in.

<p align="center">
  <a href="docs/images/iphone-devices-en.png"><img src="docs/images/iphone-devices-en.png" width="21%" align="middle" alt="iPhone · Devices and remaining quota"></a>
  &nbsp;
  <a href="docs/images/iphone-tasks-en.png"><img src="docs/images/iphone-tasks-en.png" width="21%" align="middle" alt="iPhone · Active tasks and suggested follow-ups"></a>
  &nbsp;
  <a href="docs/images/mac-devices-en.png"><img src="docs/images/mac-devices-en.png" width="47%" align="middle" alt="Mac · Authorized devices, persistent pairing and last activity"></a>
  <br>
  <sub>Sample data · iOS Simulator and Mac. Click to enlarge.</sub>
</p>

**Authorized devices** · On Mac, click **Authorized devices** on the right. On Linux, run `./codetinue status` in another terminal as the same user.

```console
$ ./codetinue status
Authorized devices  1
iPhone · 7C3A    Recently active
Last contact  8s ago    Expires  15:42
Permissions   Read-only
```

<sub>The short ID lasts for one grant. Recent activity means communication in the last 60 seconds.</sub>

## Setup

Mac uses your preferred language at launch. Linux follows the current terminal locale. Both support English and Simplified Chinese.

**iPhone** · We plan to launch on the App Store soon and will post the link here. For now, use the `cc-live-4` beta.

### Mac

1. Sign in to Codex on an Apple silicon Mac running macOS 26+. [Download the notarized app](https://github.com/0xfei/CodexContinue/releases/download/v0.1.0/CodeTinue-0.1.0-macos-arm64-notarized.zip), unzip it, open it and click **Install**.
2. Scan with your iPhone and compare both codes. Click **Allow connection** to stay paired across logins. Option-click **Install** for a temporary connection.
3. Click the menu bar bee to change **Permissions** or revoke access under **Authorized devices**. Sharing covers eligible sessions across your projects.

### Linux

1. SSH in as a non-root user signed in to Codex CLI. [Build from source, verify and extract](docs/linux.md#en), then run this in the extracted directory with your project path.

   ```sh
   ./codetinue pair --project "$HOME/my-project"
   ```

2. Scan, compare the full codes and enter the last four characters in the terminal. Keep it open. Press `Ctrl+C` to stop sharing.

Only the selected project is shared, read-only by default. Add `--allow-send` only for a trusted project with no other writers.

**Using CodeTinue** · Check progress and reply in eligible threads. With persistent Mac pairing and a compatible iPhone, queue text or an image. Once the Mac confirms the queue, your phone can go offline. The Mac tries once in the same thread after the turn finishes normally. Immediate follow-ups require a direct connection and separate permission. QR codes expire after 2 minutes. Temporary Mac connections and Linux sessions last up to 30 minutes.

**Privacy and connectivity** · Pairing requires a reachable relay. Relays can see IP addresses, timing and traffic volume. Tap **Retry** after a network timeout. Revoking access won’t erase saved copies on your phone. [Privacy](PRIVACY.md) · [Security](SECURITY.md)

---

[Mac 0.1.0](https://github.com/0xfei/CodexContinue/releases/tag/v0.1.0) · [Mac SHA-256](https://github.com/0xfei/CodexContinue/releases/download/v0.1.0/CodeTinue-0.1.0-macos-arm64-notarized.zip.sha256) · [Linux 源码构建 / Build Linux](BUILD.md)

[工作原理 / Architecture](docs/architecture.md) · [自行构建 / Build](BUILD.md) · [参与贡献 / Contributing](CONTRIBUTING.md)

独立项目 · [MIT License](LICENSE) · 本仓库原创内容可免费使用、修改、分发和商用。iPhone App 与第三方依赖另行授权。<br>
Independent project. Free for personal and commercial use under MIT. The iPhone app and third-party dependencies have separate terms.
