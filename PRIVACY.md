# Linux · 数据与权限 / Data and permissions

仅共享指定项目的名称、会话名、状态、时间、进度和最新文字成果。内容可能包含敏感信息，手机可能保留副本。默认只读。启用发送后，消息进入原会话，由已配置的模型和工具处理。临时控制套接字与防重摘要位于当前用户的私有临时目录。正常退出清理本次授权数据，异常退出可能留下摘要。Tailcat 目录或中继可能看到 IP、时间和流量大小。撤销无法清除手机缓存或撤回已提交的消息。

The selected project name, thread names, status, timestamps, progress and latest text results may contain sensitive data. The phone can retain copies. Sharing is read-only by default. Opt-in follow-ups go to the configured model and tools in the original thread. A private temporary directory holds the local control socket and deduplication records. A crash may leave temporary data behind. Tailcat infrastructure can observe network metadata. Revocation stops future access and cannot undo work or delete phone copies.

---

# Mac 0.3.0 · 数据与权限 / Privacy

**授权覆盖当前用户支持的项目，暂时不能选择单个项目。** 请只在可以接受该范围的账户下配对。即便移除代码块及部分路径，文字、图片和视频仍可能泄露代码、个人信息或凭据。

| 环节 | Mac 如何处理 | 手机可见范围 |
| --- | --- | --- |
| 发现 | 从本地 Codex SQLite 索引筛选最近一天更新的未归档桌面会话，最多检查 80 条，读取日志尾部 | 任务名称、状态、进度、时间、最多 16 项完成成果和可用的用量信息 |
| 文字及媒体 | 选取当前轮次进展、回答及其中的本地媒体引用。短摘要可以继续请求较长正文 | 部分进展历史、成果、建议、图片和视频预览。不提供任意目录浏览或完整日志下载 |
| 消息 | 校验设备签名、目标和有效期，通过本地 Codex 提交。消息按原账户及项目的正常规则处理，可能触发工具调用 | 当前任务状态、提交回执和新成果。已进入 Codex 的内容可能保留在原会话 |
| 连接 | 配对信息驻留于进程，使用临时目录记录本次操作回执、处理视频。正常结束后清理临时目录 | 邀请有效期约 2 分钟，连接从本次服务启动起最长 30 分钟。手机可保留已经同步的内容 |

CodeTinue 没有自建账号或任务同步服务。公共目录或中继可见 IP 地址、时间和流量大小。Mac 的「卸载」阻止此版本的新操作，不会删除手机副本、取消已在执行的 Codex 工作或撤销独立旧版授权。异常退出可能留下临时文件。[实现入口](docs/architecture.md)

All eligible projects are in scope. The Mac reads recent desktop records, sends selected progress, results, usage and requested previews, and handles signed follow-ups using your Codex account. Filtering cannot guarantee that sensitive text or media is absent. Third-party network infrastructure can see metadata. Temporary receipts or video fragments may survive a crash. Revocation does not erase copies already received or undo work submitted to Codex.

---

# CodeTinue 桌面测试版的隐私边界

本页对应独立 Mac 安装包中的第一版只读协议。查看范围涵盖当前 Codex 数据目录内支持的所有项目，不能按项目排除。不能接受这个范围时，请不要扫码授权。

| 数据 | Mac 上的处理 | 离开 Mac 的内容 |
| --- | --- | --- |
| Codex 启用配置、索引及日志 | 读取配置、未归档会话的索引和对应日志，识别正在进行的任务。解析时可能涉及完整记录 | 已配对手机能看到电脑名、任务短编号、名称、开始时间、最近一条进展或读取错误 |
| 任务文字 | 名称截取至多 64 字，进展至多 160 字。短文本仍可能包含输入原文、项目名、路径、代码片段或其他敏感信息 | 加密发给已授权设备。没有发送完整日志、文件或附件的接口 |
| 配对与管理 | Mac 在当前用户的 Library/Application Support/CodeTinue 下保存授权、安装状态和控制文件。device.json 包含私钥，不能共享、同步或附在问题报告中 | 二维码包含短时邀请。手机在配对时取得连接凭据。公共目录与中继可能看到 IP、时间和流量大小 |
| 缓存与退出 | 当前服务在内存中保留读取跟踪和任务快照。退出 Codex 窗口不等于停用后台服务 | 撤销阻止以后读取。已收到的数据和手机本机记录需要在手机上另行处理 |

没有自建账号、云端数据库或任务收集服务。网络连通性依赖第三方组件。授权不允许手机写入、审批或执行工具。若丢失手机，使用 Mac 管理应用的「撤销手机授权」，不要求手机在线。全局禁用仅暂停服务，重新启用时可沿用已有授权。

可从 [任务读取](internal/tasks/list.go)、[传输与存储](host/server.go)、[协议字段](internal/link/link.go) 和 [撤销流程](host/lifecycle.go) 核对。手机应用独立维护。
