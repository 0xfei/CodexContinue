# CodeTinue

[简体中文](#zh) · [English](#en) · [Mac 预发布版 / Mac prerelease](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.3) · [Linux 预发布版 / Linux prerelease](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-linux.2)

<a id="zh"></a>
## 在 iPhone 上继续 Mac 或 Linux 上的 Codex 会话

离开电脑后，在 iPhone 上查看任务进展、阅读已完成的回答，给可继续的原会话发送消息。Codex 在你的 Mac 或 Linux 服务器上运行。Mac 还支持图片和视频预览。

**先确认手机版本。** 需要单独安装支持 `cc-live-4` 的 CodeTinue iPhone App。本仓库只提供电脑端，未提供 iPhone 下载或 Android APK。旧只读客户端不能连接新版，原有授权不会自动增加权限。

### Linux 服务器

[下载安装包和校验文件，查看 SSH 配对步骤](docs/linux.md#zh)。支持 x86-64 和 ARM64。使用已登录 Codex CLI 的普通用户，无需 Mac、桌面环境或开发工具。解压后运行以下命令，替换为自己的项目目录。

```sh
./codetinue pair --project "$HOME/my-project"
```

第 2 构建可在授权有效期内从临时读取故障恢复。升级请先停止旧进程，将整包解压到新目录，再重新配对。

扫码后核对完整确认码，在终端输入后四位。默认只读。仅在没有其他写入者的可信项目上加 `--allow-send` 开启文字指导。前台共享最长 30 分钟，按 Ctrl+C 停止。已在 x86-64 上模拟手机联调，ARM64 和真机跨网仍待实测。

### Mac 安装与连接

**0.3.0 第 3 构建** · [SHA-256 校验文件](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip.sha256)

单条会话损坏时，其他会话仍可查看。任务索引暂时不可用时，Mac 会暂停发送，保留有效连接。索引恢复后，手机下次读取即可刷新，无需在授权期内重新扫码。

**升级前**，请结束当前共享并退出旧应用，用解压后的完整应用替换原文件。若装过只读插件，请先在旧管理工具中撤销授权并停用旧插件。新应用不会替你关闭独立的旧服务。

1. 准备一台运行 macOS 26 或更高版本的 Apple 芯片 Mac，确保已登录 Codex 桌面客户端并能正常使用。
2. [下载签名并经 Apple 公证的 Mac ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip)（8.81 MiB）。解压，打开 **CodeTinue.app**，点 **安装**。也可先将完整应用拖入「应用程序」。无需终端、Python、Go 或 Xcode。
3. 用 iPhone 上的 CodeTinue 扫描二维码。邀请两分钟内有效。核对两端确认码，只有在本人发起且号码一致时，才在 Mac 点 **允许连接**。请勿分享二维码或确认码。
4. 从手机查看进度和成果。首次发送可选一条独立的已完成测试会话，输入「用一句话概括刚才的结果」，再回原会话核对。桌面正在使用的会话可能只能查看。

连接成功后窗口会在 10 秒后收起。点菜单栏蜜蜂可重新打开。每次连接从服务启动起最长 30 分钟。点 **安装** 可重新扫码，点 **卸载** 撤销此版应用的全部连接与邀请。卸载保留应用文件和 Codex 会话，手机已有内容需另行清除。

### Mac 工作原理与权限

- Mac 从本地 Codex 索引和会话记录提取近 24 小时的进展、成果和用量。使用中的任务按已记录的进展更新，无法逐字直播。各项目都可能出现在列表中，暂不支持逐项目选择。
- 图片和视频预览按需生成。文字和媒体可能包含敏感信息。请只授权可信设备。[查看数据范围](PRIVACY.md)
- 两端通过 Tailcat 加密连接。CodeTinue 没有自建账号或云端同步服务。公共目录与中继可能看到 IP 地址、时间和流量大小。
- 手机提交带签名的指令，Mac 核验设备、会话、轮次和成果版本，再通过本机 Codex App Server 继续原会话。使用现有 Codex 账户和额度。此版不提供通用远程审批或远程终端。

[实现与源码索引](docs/architecture.md) · [自行构建](BUILD.md) · [Linux 安装与权限](docs/linux.md) · [安全说明](SECURITY.md)

---

<a id="en"></a>
## Continue a Codex conversation from your iPhone

Follow progress, read completed replies and send follow-ups to eligible threads. Codex runs on your Mac or Linux server. Mac also supports image and video previews.

**A separate CodeTinue iPhone app supporting `cc-live-4` is required.** This repository provides the computer side only. It includes no iPhone download or Android APK. Legacy read-only pairings do not gain new permissions.

### Linux server

[Download the x86-64 or ARM64 archive and checksum, then pair over SSH](docs/linux.md#en). Use the non-root account that runs your signed-in Codex CLI. No Mac, desktop environment or developer tools are required.

Build 2 recovers from temporary read failures during the same grant. To upgrade, stop the previous process, extract the entire archive into a new directory and pair again.

Run `./codetinue pair --project "$HOME/my-project"` with your own workspace path. Scan the QR, compare the full codes and enter the last four characters in the terminal. Sharing is read-only by default. Use `--allow-send` only on trusted projects without other writers. Keep the terminal open for up to 30 minutes. Ctrl+C stops sharing. Tests used a simulated phone on x86-64. ARM64 runtime and real iPhone networking remain unverified.

### Mac setup

**0.3.0 build 3** · [SHA-256 checksum](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip.sha256)

A damaged session no longer hides healthy conversations. If the task index becomes unavailable, the Mac blocks sends and keeps the active connection. The next successful read restores the feed without another scan during the grant.

**Upgrading?** Stop sharing, quit the older app and replace the whole app bundle. If you used a separate read-only plugin, revoke access in its manager and disable the plugin. The new app does not stop those services for you.

1. Use an Apple silicon Mac with macOS 26 or later and a working, signed-in Codex desktop client.
2. [Download the signed and notarized Mac ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.3/CodeTinue-0.3.0-3-macos-arm64-notarized.zip). Unzip it, optionally move the entire app to Applications, open **CodeTinue.app** and choose **安装** (Install). No terminal or developer tools are required.
3. Scan the QR code with CodeTinue on your iPhone within two minutes. Choose **允许连接** (Allow connection) only if you initiated the request and the codes match. Keep both codes private.
4. Try a follow-up on a completed, non-sensitive test thread and check the original conversation. A busy desktop thread may be view-only. Updates show recorded progress, not a live token stream.

The window hides ten seconds after connection. Click the bee in the menu bar to return. Sessions last up to 30 minutes from service startup. Choose **安装** to pair again or **卸载** to revoke all invitations and connections in this app. The app, Codex history and previously received phone data remain.

### How the Mac app works

The Mac reads recent local Codex records across projects and generates media previews on demand. Text, usage data and media may be sensitive. A Tailcat encrypted connection carries the data. Third-party directories and relays can observe network metadata. No CodeTinue account or hosted sync service is required.

The Mac verifies signed requests against the device, thread, turn and result revision before asking the local Codex App Server to continue a conversation. This uses your existing Codex account and quota. General command approvals and remote shell access are unavailable.

[Architecture](docs/architecture.md) · [Build from source](BUILD.md) · [Privacy](PRIVACY.md) · [Linux setup](docs/linux.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md)

**协议支持 / Protocol support** · [Mac](pilot/live/desktop/) 和 [Linux](linux/) 仅维护 `cc-live-4`，不接受旧版二维码。Both platforms support only `cc-live-4`. Older implementations are available in Git history only.

独立项目，许可证尚未确定。 / Independent project. No project license has been selected.
