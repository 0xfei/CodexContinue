# CodeTinue · iPhone 使用指南 / iPhone setup

[English](#english) · [隐私政策 / Privacy](iphone-privacy.md) · [公开支持 / Support](https://github.com/0xfei/CodexContinue/issues)

## 先看示例

iPhone 需 iOS 18 或更高版本。未配对时，点「体验离线示例」，打开「示例 Mac」。点最近完成的任务查看结果，也可以编辑建议、模拟发送或处理示例审批。所有示例操作仅在手机上模拟。点「退出示例」返回。

## 安装 Mac 配套工具

1. 使用搭载 Apple 芯片、运行 macOS 26 或更高版本的 Mac。先确认你已在电脑上登录 Codex，能正常运行任务。CodeTinue 不提供第三方账号或服务访问资格。
2. 在 Mac 上打开 [Mac 下载页](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.9)，选择已公证的 [CodeTinue 0.3.0 构建 9 ZIP](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.9/CodeTinue-0.3.0-9-macos-arm64-notarized.zip)。这是预发布版本。解压并打开 CodeTinue，点「安装」。如系统无法验证应用，请停止安装，勿关闭系统保护。
3. 在 iPhone 上点「扫码连接」，阅读共享范围并决定是否同意。允许相机后扫描电脑上的二维码。二维码约两分钟有效，切勿转发。仅在两端确认码完全一致时，在电脑上点「允许连接」。需要临时连接时，按住 Option 再点 Mac 的「安装」。
4. 保持电脑在线且唤醒。打开手机里的电脑，查看进度，展开最近的结果。支持续接时可编辑后发送。核对请求的对象、原因和范围，再决定是否批准。Mac 共享范围可能覆盖当前用户的多个项目。
5. 在菜单栏点蜜蜂 →「授权选项」调整权限，或在「已授权设备」中撤销。长期配对可在登录后恢复。手机丢失时请尽快在电脑上撤销。

Linux 用户请参考 [Linux 使用指南](linux.md)。默认仅读取指定项目的文字信息。发送需单独授权，功能与 Mac 有别。

## 常见问题

- **没有二维码或已过期**　重新打开电脑端配对窗口生成新码。请勿把邀请码、确认码、真实会话或工作截图发给支持人员。
- **无法连接**　检查电脑是否在线、系统是否允许相机和本地网络、两端能否访问连接服务。首次配对需要能访问中继。切换网络后稍候重试。手机通常无需另配 VPN。电脑仍需在受支持地区正常使用第三方服务。
- **不能发送或没有审批按钮**　请检查电脑授权和会话状态。部分会话只能查看，已有其他客户端占用的任务可能需要回到电脑操作。状态不明时先核对电脑，避免重复发送。
- **反馈问题**　请到 [GitHub Issues](https://github.com/0xfei/CodexContinue/issues) 提供 App 版本、系统版本和不含敏感数据的复现步骤。帖子公开可见。

## English

**Try it first.** On iOS 18 or later, choose **Explore offline demo** before pairing. Open **Sample Mac**, expand a recent result, edit and send a sample suggestion, or review a sample approval. Demo actions are local simulations. Choose **Exit demo** to return.

### Connect a Mac

1. Use an Apple silicon Mac running macOS 26 or later. Sign in to Codex on the computer and verify that you can run a task. CodeTinue does not provide third-party accounts or service access.
2. Visit the [Mac release](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-mac.9) and download the [notarized ZIP for 0.3.0 build 9](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-mac.9/CodeTinue-0.3.0-9-macos-arm64-notarized.zip). This is a prerelease. Unzip it, open CodeTinue and click **Install**. Stop if macOS cannot verify the app. Leave system protections on.
3. On iPhone, tap **Scan to Connect**, review the data sharing notice, and choose whether to proceed. Allow camera access to scan the code. Codes expire after about two minutes. Keep them private. Only click **Allow Connection** on the computer if both confirmation codes match. To pair temporarily, hold Option when clicking Install on the Mac.
4. Keep the computer awake and online. Tap the computer to check progress, expand a result, or send a follow-up where available. Review the target, reason and scope before approving an action. Mac access can include multiple projects for the current user.
5. Click the bee in the menu bar to manage permissions or revoke access under **Authorized Devices**. Persistent pairing can resume after login. Revoke access promptly if your phone is lost.

For Linux, see the [Linux guide](linux.md). Text access is read-only for the selected project by default. Sending needs separate permission.

### Troubleshooting

- **Expired code** — Open the pairing window again. Never post codes, private sessions or work screenshots.
- **Connection failed** — Check camera and local network permissions. Keep the host online and the relay reachable during pairing. Retry after switching networks.
- **No reply or approval controls** — Check host permissions and session state. Some sessions are read-only or controlled by another client. Check the host before resending an unconfirmed request.
- **Need help?** Open a [GitHub issue](https://github.com/0xfei/CodexContinue/issues) with app and OS versions and safe steps to reproduce. Issues are public.

CodeTinue is independently developed and is not affiliated with or endorsed by OpenAI.
