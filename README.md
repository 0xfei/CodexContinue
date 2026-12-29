# CodeTinue

[简体中文](#zh) · [English](#en)

<a id="zh"></a>
## 在 iPhone 上查看 Mac 的 Codex 进展

Mac 运行 Codex，iPhone 用 CodeTinue 扫码配对。之后你可以在手机上刷新，查看正在进行的任务和最近一条进展。无需注册 CodeTinue 账号。

**当前仅提供 Mac 只读测试版源码。** 本仓库不含 iPhone App，尚无正式签名和公证的下载包。请使用独立测试账户和未绑定的测试手机。此版本不能发消息、批准操作或控制服务器。

### 安装到 Mac

需要 Apple 芯片、macOS 26 或更新版本，以及支持本地插件的 Codex 桌面客户端。手机需要另行安装兼容第一版只读协议（`cc-read-1`）的 CodeTinue。

| 手上有什么 | 怎么做 |
| --- | --- |
| 可信的 Mac 测试包 | 解压 ZIP，打开 **CodeTinue.app**，选择「安装或更新并连接」。无需终端、Go 或 Xcode。 |
| 完整的 CodeTinue.app | 可以先拖入个人「应用程序」文件夹（`~/Applications`），再打开并选择「安装或更新并连接」。保留应用，方便管理。 |
| GitHub 源码 | 选择 [Code → Download ZIP](https://github.com/0xfei/CodexContinue/archive/refs/heads/main.zip)，解压后在仓库根目录运行下方命令。 |

自行构建需要 Go 1.27.5、Xcode 和 Python 3，首次构建需要下载 Go 依赖。使用新的构建目录，避免覆盖旧 App。

```sh
bash scripts/build-mac.sh --app
```

打开生成的 `dist/CodeTinue.app`，按上表安装。管理工具会查找 Codex CLI、注册专用插件源、安装插件并启动后台服务。单独复制文件不会启用服务。请勿手动修改 Codex 插件缓存或直接注册源码里的 marketplace。

本地构建使用临时签名。如果 macOS 拦截，请停止，不要关闭系统保护。详见[构建说明](BUILD.md)。

### 配对与使用

1. Mac 出现二维码后，在 iPhone 的 CodeTinue 中扫码。邀请约两分钟有效，请勿转发。取消或过期后，在 Mac 选「配对或恢复」。
2. 核对两端确认码，阅读共享范围。只有你本人发起且号码完全一致时，才在 Mac 选「允许连接」。否则选「拒绝」。
3. 在 Mac 上运行一个不含敏感信息的 Codex 测试任务，在手机刷新查看。若手机未保存配对，请先在 Mac 撤销再重新配对。

**你允许手机看什么？** 当前用户的所有项目都在范围内，无法单独排除项目。Mac 读取启用配置、索引及未归档的受支持本地主会话日志，扫描可能涉及完整记录。手机收到电脑名、活动任务短编号、名称（最多 64 字）、开始时间、最近进展（最多 160 字）和读取错误。短文本也可能包含原文、路径或代码。

快照和跟踪信息保存在 Mac 内存中。授权文件 `~/Library/Application Support/CodeTinue/device.json` 含私钥，请勿分享或同步。连接使用 Tailcat 加密，第三方目录或中继可能看到 IP、时序和流量大小，连通性不保证。没有自建云服务。

### 后续管理

- **暂停或更新**　在 Codex 插件列表全局禁用可暂停共享，退出 Codex 不会撤销。更新前需重新启用，再打开新版 App 选「安装或更新并连接」。升级保留授权，版本切换失败时会暂停共享，请用完整包重试。
- **撤销或卸载**　在 Mac 打开 CodeTinue，选「撤销手机授权」，无需联网、手机或 Codex。手机上的记录需另行移除。「卸载插件」先撤销再移除专用源和插件，需要 Codex CLI。最后可将 App 移到废纸篓。即使手动移除了插件，仍应在 App 撤销。旧版插件的独立授权不受影响。

[隐私](PRIVACY.md) · [安全](SECURITY.md) · [贡献](CONTRIBUTING.md) · [发布检查](RELEASING.md)

---

<a id="en"></a>
## Follow Codex progress on your iPhone

Run Codex on your Mac, pair your iPhone with a QR code, then refresh CodeTinue on your phone to see active tasks and their latest updates. No CodeTinue account is required.

**This repository contains the source for a read-only Mac alpha.** The iPhone app is separate. There is no Developer ID signed and notarized download yet. Use a separate test account and an unpaired test phone. This version cannot send messages, approve actions or control a headless server.

### Install on your Mac

You need an Apple silicon Mac running macOS 26 or later, a Codex desktop client with local plugin support, and the separate CodeTinue iPhone app with support for the first read-only protocol (`cc-read-1`). The Mac controls are in Chinese.

| Starting point | What to do |
| --- | --- |
| Trusted Mac test ZIP | Unzip it, open **CodeTinue.app** and choose **安装或更新并连接** (Install or update and connect). No terminal, Go or Xcode is needed. |
| Complete CodeTinue.app bundle | Optionally drag it to your personal Applications folder (`~/Applications`), then open it and select **安装或更新并连接**. Keep the app for managing access. |
| Source on GitHub | Choose [Code → Download ZIP](https://github.com/0xfei/CodexContinue/archive/refs/heads/main.zip), unzip it, and run the command below from the repository root. |

Building requires Go 1.27.5, Xcode and Python 3. The first build downloads Go dependencies. Use a fresh build directory to avoid overwriting an existing app.

```sh
bash scripts/build-mac.sh --app
```

Open `dist/CodeTinue.app` and follow the installation steps above. The manager locates the Codex CLI, registers a dedicated local marketplace, installs the plugin and starts the background service. Copying files alone does not enable it. Do not edit the Codex plugin cache or register the source marketplace directly.

Local builds are ad hoc signed. If macOS blocks the app, stop and leave system protections enabled. See the [build guide](BUILD.md) (Chinese).

### Pair and check progress

1. Scan the Mac QR code with CodeTinue on your iPhone. The invitation expires in about two minutes. Keep it private. If it expires or you cancel, choose **配对或恢复** (Pair or recover) on your Mac.
2. Compare the codes and review what you will share. Choose **允许连接** (Allow connection) on the Mac only if you initiated pairing and the codes match exactly. Otherwise choose **拒绝** (Reject).
3. Run a non-sensitive Codex test task on the Mac and refresh your phone. If the phone failed to save the pairing, revoke access on your Mac before pairing again.

**What can the phone see?** All projects for the current Codex user are in scope. You cannot exclude individual projects. The Mac reads enablement settings, indexes and supported unarchived local main-session logs. Scanning can involve complete records. The phone receives the computer name, short active task IDs, titles (up to 64 characters), start times, latest updates (up to 160 characters) and read errors. Even short excerpts can include original text, paths or code.

The Mac keeps snapshots and tracking data in memory. The authorization file at `~/Library/Application Support/CodeTinue/device.json` contains a private key. Never share or sync it. Connections use Tailcat encryption. Third-party directories or relays may see IP addresses, timing and traffic volume. Connectivity is not guaranteed. CodeTinue operates no cloud service.

### Manage access

- **Pause or update.** Disable CodeTinue globally in Codex to pause sharing. Quitting Codex does not revoke access. Re-enable before updating, then open the new app and select **安装或更新并连接**. Updates retain pairing. If switching versions fails, sharing pauses. Retry with the complete package.
- **Revoke or uninstall.** Select **撤销手机授权** (Revoke phone access) on your Mac, even offline or without Codex or your phone. Remove phone records separately. **卸载插件** (Uninstall plugin) revokes access first, then uses the Codex CLI to remove the plugin and its marketplace. You can then trash the app. If you removed the plugin manually, still revoke in the app. Legacy plugin authorizations are independent.

[Privacy](PRIVACY.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [Release checks](RELEASING.md) (Chinese)

第三方声明位于 App 内 / Third-party notices in the app — `Contents/Resources/marketplace/plugins/codetinue/THIRD-PARTY-NOTICES.txt`

CodeTinue 为独立项目，许可证待定。 / CodeTinue is an independent project. A license has not yet been selected.
