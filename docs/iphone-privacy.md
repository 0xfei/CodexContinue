# CodeTinue · iPhone 隐私政策 / iPhone privacy policy

2026-12-30 · [English](#english) · [使用与支持 / Support](iphone-support.md) · [电脑端说明 / Host details](../PRIVACY.md)

## 简体中文

这份政策适用于 CodeTinue iPhone 应用。CodeTinue 无需单独注册，不包含广告或跨应用跟踪。离线示例使用虚构数据，示例操作不会发送给电脑或 AI 服务。

**设备与连接。** 相机只用于扫描配对码，应用不保存或上传相机画面。本地网络用于发现连接路径和与授权电脑通信。配对身份和密钥保存在设备钥匙串中。请只与自己拥有且信任的电脑配对。任务内容在手机和电脑间加密传输，优先直连，必要时经过中继。Tailcat 使用的目录和中继基础设施可能接触到网络地址、连接时间、设备公钥和流量大小。请参阅 [Tailscale 隐私说明](https://tailscale.com/privacy-policy)。

**会话与 AI。** 经授权的电脑可向手机发送电脑名、项目和会话名称、进度、结果、媒体、文件、权限请求和用量等信息。这些信息可能包含个人或工作数据。Mac 的授权可能覆盖当前用户的多个项目。Linux 默认仅读取指定项目。发送的文字、选择的图片及审批决定会交给已配对电脑。电脑上的 Codex、已配置的模型服务商（例如 OpenAI）及工具可能处理内容和相关会话上下文。服务商和电脑端的保留规则取决于用户自己的账户、设置和协议，详见 [OpenAI 隐私政策](https://openai.com/policies/privacy-policy/)。仅在有权共享相关内容时同意配对、发送或批准。批准可能使电脑执行操作。

**可选功能。** 照片通过系统选择器选取，发送前缩放并重新编码。语音输入使用设备端识别，录音不会作为指令发送，确认后的文字可发送给电脑。麦克风、语音识别和通知权限可在 iOS 设置中关闭。额度提醒在本机安排。打开应用时可能通过 HTTPS 获取公开的额度重置预告，请求包含常规网络信息和缓存标识，不附带会话、个人用量或账户凭据。该端点配置为关闭常规访问日志。

**保存与删除。** CodeTinue 不建立任务或对话的开发者云端资料库。手机可在本机保存配对、已同步的部分内容、提醒偏好、传输记录和缓存。应用会尝试在关联会话结束满 24 小时后清理不再使用的临时下载，传输、使用中或未运行应用时清理可能延后。要停止共享，请在电脑端撤销授权，并在手机的设备列表中长按对应电脑并移除。移除操作不会撤回已提交的内容，也不删除手动导出的文件、电脑记录或第三方服务里的数据。导出的副本需从目标位置另行删除。请在删除应用前撤销授权并移除配对。

**联系。** 通过 [GitHub Issues](https://github.com/0xfei/CodexContinue/issues) 提交一般问题或数据删除咨询。帖子公开，请勿提交个人信息、配对码、私钥或真实会话。GitHub 根据其[隐私声明](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement)处理账户、帖子和附件。如需删除自己发布的资料，可编辑或删除相关内容，或联系 GitHub 支持。政策变动会更新本页日期。

## English

This policy covers the CodeTinue iPhone app. No separate CodeTinue registration is required. The app contains no advertising or cross-app tracking. The offline demo uses fictional data and sends no demo actions to a computer or AI service.

**Devices and connectivity.** The camera scans pairing codes. CodeTinue does not store or upload camera frames. Local network access helps establish connections with authorized computers. Pairing identities and keys are stored in the device Keychain. Only pair with computers you own and trust. Task content is encrypted between the phone and host. Connections use a direct path when possible or a relay when needed. Directory and relay infrastructure used by Tailcat may observe network addresses, timestamps, device public keys and traffic volume. See the [Tailscale privacy policy](https://tailscale.com/privacy-policy).

**Sessions and AI.** Your authorized host can share computer, project and session names, progress, results, media, files, permission requests and usage information. These may include personal and work data. Mac access can cover multiple projects for the current user. Linux access defaults to reading a selected project. Messages, selected images and approval decisions go to the paired computer. Codex, configured model providers such as OpenAI, and tools on the host may process this content and session context. Your own account, settings and agreements govern retention by the host and providers. See the [OpenAI privacy policy](https://openai.com/policies/privacy-policy/). Only consent, send or approve when authorized to share the data. Approvals may trigger actions on the computer.

**Optional features.** Images selected with the system picker are resized and re-encoded before sending. Dictation uses on-device recognition. Audio is not sent as an instruction. Reviewed text can be sent to the host. Manage microphone, speech recognition and notification permissions in iOS Settings. Usage alerts are scheduled locally. The app may fetch public reset forecasts over HTTPS when opened. Requests include ordinary network information and a cache tag, without session content, personal usage or account credentials. Routine access logging is disabled for this endpoint.

**Retention and deletion.** CodeTinue does not maintain a developer cloud database of tasks or chats. The phone can keep pairing information, portions of synced content, notification preferences, transfer records and caches. The app attempts to clean up unused temporary downloads once the associated session has been over for 24 hours. Active transfers, files in use or the app being closed can delay cleanup. Revoke access on the host, then press and hold the computer in the device list and remove it on iPhone. This cannot recall submitted data or remove exported files, host records or copies held by other services. Delete exports at their destination. Revoke and remove pairings before deleting the app.

**Contact.** For general help or deletion inquiries use [GitHub Issues](https://github.com/0xfei/CodexContinue/issues). Posts are public. Never include personal information, codes, keys or private sessions. GitHub handles accounts, posts and attachments under its [privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement). Edit or remove your own posted information or contact GitHub Support. Updates to this policy will carry a new date.
