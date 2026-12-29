# CodeTinue

[简体中文](#zh) · [English](#en) · [Mac 预发布版 / Mac prerelease](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.2)

<a id="zh"></a>
## 在 iPhone 上继续 Mac 的 Codex 会话

离开电脑后，在 iPhone 上查看任务进展、阅读已完成的回答、预览图片和视频。需要调整方向时，给可以继续的原会话发送一条消息。Mac 负责运行 Codex，保持开机、联网并运行 CodeTinue 即可。

**先确认手机版本。** 需要单独安装支持 `cc-live-4` 的 CodeTinue iPhone App。本仓库只提供电脑端，未提供 iPhone 下载或 Android APK。旧只读客户端不能连接新版，原有授权不会自动增加权限。

### 安装与连接

1. 准备一台运行 macOS 26 或更高版本的 Apple 芯片 Mac，确保已登录 Codex 桌面客户端并能正常使用。
2. [下载签名并经 Apple 公证的 Mac ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.2/CodeTinue-0.3.0-2-macos-arm64-notarized.zip)（8.81 MiB）。解压，打开 **CodeTinue.app**，点 **安装**。也可先将完整应用拖入「应用程序」。无需终端、Python、Go 或 Xcode。
3. 用 iPhone 上的 CodeTinue 扫描二维码。邀请两分钟内有效。核对两端确认码，只有在本人发起且号码一致时，才在 Mac 点 **允许连接**。请勿分享二维码或确认码。
4. 从手机查看进度和成果。首次发送可选一条独立的已完成测试会话，输入「用一句话概括刚才的结果」，再回原会话核对。桌面正在使用的会话可能只能查看。

连接成功后窗口会在 10 秒后收起。点菜单栏蜜蜂可重新打开。每次连接从服务启动起最长 30 分钟。点 **安装** 可重新扫码，点 **卸载** 撤销此版应用的全部连接与邀请。卸载保留应用文件和 Codex 会话，手机已有内容需另行清除。

### 工作原理与权限

- Mac 从本地 Codex 索引和会话记录提取近 24 小时的进展、成果和用量。使用中的任务按已记录的进展更新，无法逐字直播。各项目都可能出现在列表中，暂不支持逐项目选择。
- 图片和视频预览按需生成。文字和媒体可能包含敏感信息。请只授权可信设备。[查看数据范围](PRIVACY.md)
- 两端通过 Tailcat 加密连接。CodeTinue 没有自建账号或云端同步服务。公共目录与中继可能看到 IP 地址、时间和流量大小。
- 手机提交带签名的指令，Mac 核验设备、会话、轮次和成果版本，再通过本机 Codex App Server 继续原会话。使用现有 Codex 账户和额度。此版不提供通用远程审批或远程终端。

[实现与源码索引](docs/architecture.md) · [自行构建](BUILD.md) · [Linux 接入调研](docs/linux.md) · [安全说明](SECURITY.md)

---

<a id="en"></a>
## Continue a Codex conversation from your iPhone

Follow work in progress, read completed replies, preview images and video, and send follow-ups to eligible threads. Keep the Mac awake, online and running CodeTinue. Codex runs on your Mac.

**A separate CodeTinue iPhone app supporting `cc-live-4` is required.** This repository provides the computer side only. It includes no iPhone download or Android APK. Legacy read-only pairings do not gain new permissions.

### Get started

1. Use an Apple silicon Mac with macOS 26 or later and a working, signed-in Codex desktop client.
2. [Download the signed and notarized Mac ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.2/CodeTinue-0.3.0-2-macos-arm64-notarized.zip). Unzip it, optionally move the entire app to Applications, open **CodeTinue.app** and choose **安装** (Install). No terminal or developer tools are required.
3. Scan the QR code with CodeTinue on your iPhone within two minutes. Choose **允许连接** (Allow connection) only if you initiated the request and the codes match. Keep both codes private.
4. Try a follow-up on a completed, non-sensitive test thread and check the original conversation. A busy desktop thread may be view-only. Updates show recorded progress, not a live token stream.

The window hides ten seconds after connection. Click the bee in the menu bar to return. Sessions last up to 30 minutes from service startup. Choose **安装** to pair again or **卸载** to revoke all invitations and connections in this app. The app, Codex history and previously received phone data remain.

### How it works

The Mac reads recent local Codex records across projects and generates media previews on demand. Text, usage data and media may be sensitive. A Tailcat encrypted connection carries the data. Third-party directories and relays can observe network metadata. No CodeTinue account or hosted sync service is required.

The Mac verifies signed requests against the device, thread, turn and result revision before asking the local Codex App Server to continue a conversation. This uses your existing Codex account and quota. General command approvals and remote shell access are unavailable.

[Architecture](docs/architecture.md) · [Build from source](BUILD.md) · [Privacy](PRIVACY.md) · [Linux feasibility](docs/linux.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md)

**Version guide** · [Mac 0.3.0](pilot/live/desktop/) uses `cc-live-4`. The [older plugin](marketplace/) uses `cc-read-1` and has a separate build and authorization model. Linux is under investigation.

独立项目，许可证尚未确定。 / Independent project. No project license has been selected.
