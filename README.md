# CodeTinue

**用 iPhone 远程管理 Codex 会话，支持 Mac 和 Linux 服务器。**

Manage Codex sessions on your Mac or Linux server from your iPhone.

[简体中文](#zh) · [English](#en) · [Mac 下载 / Mac download](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip) · [Linux 下载 / Linux downloads](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-linux.2)

<a id="zh"></a>

## 扫码连接，随时跟进

CodeTinue 的目标是让远程跟进 Codex 任务像回一条消息一样简单。离开电脑前，扫码配对。在授权有效期内，拿起 iPhone 就能**看进度、读成果、给原会话发消息**，不用复制对话，也不用在手机上打开终端。

Codex 始终在原来的 Mac 或 Linux 服务器上运行。回到电脑，打开同一会话就能看到后续进展。

### 你的 Codex 在哪里运行？

| 设备 | 下载预发布版 | 手机上能做什么 |
| --- | --- | --- |
| **Mac** · Apple 芯片，macOS 26+ | [已签名并公证的 ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip) · [SHA-256](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip.sha256) | 查看各项目的进度、文字成果和用量，预览图片与视频，向可继续的会话发送消息 |
| **Linux** · x86-64 或 ARM64 | [按架构下载并校验](docs/linux.md) | 查看指定项目的进度、历史和文字成果。默认只读，可在配对时开启发送 |

手机需另行安装支持 `cc-live-4` 的 **CodeTinue iPhone App**。本仓库提供 Mac 和 Linux 客户端，使用预编译包无需安装开发工具。

### 连接 Mac

1. 确认已登录 Codex 桌面客户端。解压下载的 ZIP，将 **CodeTinue.app** 拖入「应用程序」，打开并点「安装」。
2. 用 iPhone 上的 CodeTinue 扫码。确认是自己发起的请求、两端确认码一致，再在 Mac 点「允许连接」。

Mac 会共享当前用户所有受支持项目的会话，暂不支持只选一个项目。点菜单栏的蜜蜂可重新打开窗口。点「安装」重新扫码，点「卸载」撤销当前连接和邀请。

### 连接 Linux 服务器

无需 Mac 或图形桌面。通过 SSH 登录运行 Codex CLI 的普通用户账户，确认 Codex 已登录。按[安装指南](docs/linux.md#commands)校验并解压后，在解压目录运行下列命令，换成你的项目路径。

```sh
./codetinue pair --project "$HOME/my-project"
```

用 iPhone 扫码，核对两端完整确认码，再在终端输入后四位。保持终端运行。按 `Ctrl+C` 停止共享。

**需要从手机发送消息？** 确认项目可信且没有其他客户端同时写入，再用下方命令配对。如果已有只读连接，请先停止共享。

```sh
./codetinue pair --project "$HOME/my-project" --allow-send
```

### 在手机上继续工作

比如，你让 Codex 跑测试，离开工位后在手机上看到两项失败。等本轮结束，打开可发送消息的原会话，直接追问。

> 这两项测试失败的原因相同吗？先帮我定位问题，暂时不要改代码。

下一轮的进度和结果会出现在原会话里，无需重新描述项目背景。

### 连接与隐私

- 二维码有效期为 2 分钟。每次授权从服务启动起最长 30 分钟。手机可查看近 24 小时的受支持会话，进度随 Codex 记录的消息更新。
- 只能给允许续接的空闲会话发送消息。请求使用原有 Codex 账户和额度，可能调用已配置的工具。断线后请先核对原会话，CodeTinue 不会自动重发。
- 无需注册 CodeTinue 账户或自建中转服务。设备通过 Tailcat 加密通信，第三方目录和中继可能看到 IP 地址、时间和流量大小。文字和媒体可能含敏感信息，撤销授权不会清除手机已保存的内容。

[数据与权限](PRIVACY.md) · [安全说明](SECURITY.md) · [工作原理](docs/architecture.md) · [从源码构建](BUILD.md) · [参与贡献](CONTRIBUTING.md)

---

<a id="en"></a>

## Pick up a Codex session from your phone

CodeTinue makes following up on a remote Codex task as simple as sending a message. Pair before you step away, then **check progress, read results and send the next instruction** in the same Codex thread from your iPhone.

Codex keeps working on your Mac or Linux server. Back at your desk, open the same conversation to see what happened next.

### Choose where Codex runs

| Device | Prerelease download | What you can do from your phone |
| --- | --- | --- |
| **Mac** · Apple silicon, macOS 26+ | [Signed and notarized ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip) · [SHA-256](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip.sha256) | Follow progress across projects, read results, check usage, preview images and videos, and reply to eligible threads |
| **Linux** · x86-64 or ARM64 | [Downloads and checksums](docs/linux.md) | Follow progress and history for one project and read text results. Read-only by default, with optional sending |

You’ll need the separate **CodeTinue iPhone app** with `cc-live-4` support. This repository provides the Mac and Linux clients. Prebuilt downloads require no developer tools.

### Connect a Mac

1. Sign in to the Codex desktop app. Unzip the download, move **CodeTinue.app** to Applications, open it and choose **安装** (Install).
2. Scan the QR code with CodeTinue on your iPhone. Choose **允许连接** (Allow connection) on the Mac only if you started the request and both codes match.

The Mac shares eligible sessions across the current user’s projects. You can’t restrict sharing to one project. Click the bee in the menu bar to reopen the window. Choose **安装** to pair again or **卸载** to revoke active connections and invitations.

### Connect a Linux server

Use SSH to sign in as the non-root user who runs your authenticated Codex CLI. No Mac or graphical desktop is required. [Verify and extract the archive](docs/linux.md#commands), then run this from the extracted directory with your project path.

```sh
./codetinue pair --project "$HOME/my-project"
```

Scan the QR code, compare the full codes and enter the last four characters in the terminal. Keep the terminal open. Press `Ctrl+C` to stop sharing.

**Want to send messages from your phone?** Use the command below only for a trusted project with no other writers. Stop any existing read-only session first, then pair again.

```sh
./codetinue pair --project "$HOME/my-project" --allow-send
```

### Continue the work

Suppose two tests fail while you’re away. Once the turn finishes, open the original thread with sending enabled and ask a follow-up.

> Did the two tests fail for the same reason? Find the cause and leave the code unchanged for now.

Track the next turn and its result in the same thread without repeating the project context.

### Connection and privacy

- The QR code expires after two minutes. Each grant lasts up to 30 minutes from service startup. You can see eligible sessions from the past 24 hours. Progress updates follow messages recorded by Codex.
- Only eligible idle threads accept follow-ups. Messages use your existing Codex account and quota and may invoke configured tools. Check the original thread after a disconnect. CodeTinue never resends automatically.
- No CodeTinue account or self-hosted relay is required. Tailcat encrypts the connection. Third-party directories and relays may see IP addresses, timing and traffic volume. Text and media may be sensitive. Revocation does not erase copies already saved on your phone.

[Privacy](PRIVACY.md) · [Security](SECURITY.md) · [Architecture](docs/architecture.md) · [Build from source](BUILD.md) · [Contributing](CONTRIBUTING.md)

---

### 升级与排障 / Upgrades and troubleshooting

升级前请停止共享，退出旧客户端并替换完整应用或解压到新目录。旧只读插件需单独撤销和停用。两端仅维护 `cc-live-4`。单条会话读取异常时，其他可读会话仍可用。列表暂时不可读时会暂停发送，授权仍有效时下次成功读取即可恢复。

Stop sharing and quit before replacing the Mac app or unpacking the Linux archive into a new directory. Revoke and disable older plugins separately. Both clients support only `cc-live-4`. Readable threads remain available if one record fails. If the list is unavailable, sending pauses until a successful refresh during the active grant.

[Mac 预发布说明 / Mac release notes](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.3) · [Linux 预发布说明 / Linux release notes](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-linux.2) · [Linux 验证范围 / Test coverage](docs/linux.md#en)

独立项目，许可证尚未确定。 / Independent project. No project license has been selected.
