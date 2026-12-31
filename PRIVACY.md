# Linux · 数据与权限 / Data and permissions

仅共享指定项目的名称、会话名、状态、时间、进度和最新文字成果。内容可能包含敏感信息，手机可能保留副本。默认只读。启用发送后，消息进入原会话，由已配置的模型和工具处理。临时控制套接字与防重摘要位于当前用户的私有临时目录。正常退出清理本次授权数据，异常退出可能留下摘要。Tailcat 目录或中继可能看到 IP、时间和流量大小。撤销无法清除手机缓存或撤回已提交的消息。

The selected project name, thread names, status, timestamps, progress and latest text results may contain sensitive data. The phone can retain copies. Sharing is read-only by default. Opt-in follow-ups go to the configured model and tools in the original thread. A private temporary directory holds the local control socket and deduplication records. A crash may leave temporary data behind. Tailcat infrastructure can observe network metadata. Revocation stops future access and cannot undo work or delete phone copies.

---

# Mac 0.1.0 · 数据与权限 / Privacy

**授权覆盖当前用户支持的项目，暂时不能选择单个项目。** 请只在可以接受该范围的账户下配对。即便移除代码块及部分路径，文字、图片和视频仍可能泄露代码、个人信息或凭据。

| 环节 | Mac 如何处理 | 手机可见范围 |
| --- | --- | --- |
| 发现 | 从本地 Codex SQLite 索引筛选最近一天更新的未归档桌面会话，最多检查 80 条，读取日志尾部 | 任务名称、状态、进度、时间、最多 16 项完成成果和可用的用量信息。已授权且支持用量查询的手机可按需读取 Mac 的系统电脑名称 |
| 文字及媒体 | 选取当前轮次进展、回答及其中支持的文件与 HTTPS 引用。短摘要可以继续请求较长正文 | 部分进展历史、成果、建议、图片和视频预览。兼容手机可请求原图、音视频、文档或 HTTPS 下载地址，访问外部地址时目标网站可见请求。不提供任意目录浏览或完整日志下载 |
| 消息 | 校验设备签名、目标和有效期，通过本地 Codex 提交。消息按原账户及项目的正常规则处理，可能触发工具调用 | 当前任务状态、提交回执和新成果。已进入 Codex 的内容可能保留在原会话 |
| 连接 | 长期配对材料保存在本机钥匙串，应用支持目录保留安装标记。登录项负责恢复。临时目录用于操作回执与视频处理 | 邀请有效期约 2 分钟。长期配对可续期，临时连接最长 30 分钟。手机可保留已同步内容 |

兼容的长期配对设备可以查看当前轮次的题目与选项。用户提交的选择或文字会随原题发回支持的 Codex 会话，可能保存在原会话记录中。

自构建 18 起，新增长期配对时，在 Mac 核码并允许连接即授予查看会话与成果、继续已完成的会话、向进行中的开发会话追加需求和沿用原会话自动审批设置的权限。已有配对保留原授权范围。文字或图片可能进入会话并触发文件修改。撤销或卸载后不能用原绑定恢复。

CodeTinue 没有自建账号或任务同步服务。公共目录或中继可见 IP 地址、时间和流量大小。Mac 的「卸载」阻止此版本的新操作，不会删除手机副本、取消已在执行的 Codex 工作或撤销独立旧版授权。异常退出可能留下临时文件。[实现入口](docs/architecture.md)

A compatible paired iPhone can display questions and choices from the current turn. Your selected or typed answer is sent with the question to the supported Codex session and may remain in its history.

Persistent pairing uses the Mac Keychain, a local installation marker and a login item. Option-click Install for a temporary session of up to 30 minutes. Starting with build 18, confirming a new persistent pairing on the Mac grants access to view sessions and results, continue completed threads, send to active development threads and reuse their automatic review settings. Existing grants retain their saved scope. Text or images may enter the thread and trigger file changes. All eligible projects are in scope. The Mac reads recent desktop records, sends selected progress, results, usage and requested previews, and handles signed follow-ups using your Codex account. An authorized phone supporting quota requests can also request the Mac computer name. Compatible phones can request original images, audio, video, documents and supported HTTPS links. External websites can see download requests. Filtering cannot guarantee that sensitive text or media is absent. Third-party network infrastructure can see metadata. Temporary receipts or video fragments may survive a crash. Revocation does not erase copies already received or undo work submitted to Codex.

### 会话历史 / Session history

在兼容的 iPhone 上打开详情后，Mac 通过 `cc-live-4` 的只读扩展 `timeline-1` 返回最近一段输入与输出。向上查看时可逐段读取近 24 小时的历史，包括输入文字、进展、回复和按需请求的图片。手机可在受保护的本地缓存中保存已查看的历史内容和缩略图。相邻间隔不超过 30 分钟时自动衔接已验证的缓存。缓存不能授权发送消息。

When you open a thread on a compatible iPhone, the Mac uses `timeline-1`, a read-only extension to `cc-live-4`, to return the latest prompt and output. You can request earlier entries from the past 24 hours one at a time, including prompts, progress, replies and images on demand. The phone can keep viewed history and thumbnails in protected local storage. It joins verified adjacent cached entries up to 30 minutes apart. Cached entries cannot authorize messages.

### Mac 本地排队 / Mac queue

主动排队后，Mac 将待发文字、图片和回执加密保存在当前用户的应用支持目录，密钥随长期授权保存在本机钥匙串。手机离线时仍可能自动提交。兼容手机可为每个会话保存最多八条独立消息，每条最多四张压缩图片，交接前可分别编辑或取消。旧版手机仍只操作一项。权限或会话变化可能暂停发送。取消或完成后只保留回执。撤销会清除本地队列，不能收回已交给 Codex 的内容。

The Mac encrypts pending text, images and receipts locally. The key is stored with the persistent grant in the Mac Keychain. A queued message can be submitted while the phone is offline. Compatible phones can keep up to eight independent messages per thread, each with up to four compressed images, and edit or cancel each before handoff. Older phones retain the single-item flow. Access or thread changes can pause delivery. Only receipts remain after cancellation or completion. Revocation clears the local queue but cannot undo a submission to Codex.

### Mac 索引读取 / Mac index access

Mac 只读查询本地索引。若 WAL 和 SHM 都缺失，且索引稳定、没有锁或回滚日志，应用可能在私有临时目录克隆整个索引，仅在本机读取。打开克隆后立即移除目录项。如果在此之前崩溃，临时文件可能残留。不会把数据库或克隆传到手机。

When both WAL sidecars are absent and the index is stable and unlocked with no rollback journal, the Mac may clone the entire index in a private temporary directory for a local read. It unlinks the clone immediately after opening it. A crash before that point could leave a temporary file. Neither database is sent to the phone.
