# 用 iPhone 管理 Linux 上的 Codex

**可行性调研，尚无可安装的 Linux 版本。** Mac 0.3.0 不能直接管理服务器。优先让 Linux 上运行 Codex 的普通用户启动一个本地 CodeTinue 进程。手机与它直接配对，Mac 无需一直在线。

## 用户会怎么用

1. 用可信终端登录自己的服务器，确认 Codex 可用。无浏览器时可按 [Codex 登录说明](https://developers.openai.com/codex/auth/) 使用设备码登录，前提是账户允许。Codex 凭据留在服务器。
2. 在该用户的交互式终端运行配对向导。终端显示短时二维码和授权范围。用 iPhone 扫码，在终端比对确认码并主动选择允许。二维码不进入服务日志或命令行参数。共享、录屏和保留回滚记录的终端都不适合配对。
3. 手机按用户设置的服务器别名查看授权的项目和任务。默认只读。发送消息、读取成果、下载媒体及处理单次权限请求需要分别授权。首版建议只开放任务进展、文字成果和向空闲会话发送消息。
4. 服务器管理员可在可信终端查看状态、暂停或离线撤销。停止用户服务会关闭通道。撤销后旧设备不得自动恢复。保留项目、Codex 登录及会话。

这是建议的使用流程，当前没有上述安装包或配对向导。只有一部手机且没有第二块屏幕时，终端二维码方案仍有操作障碍。

## 哪些会话能管理

| 来源 | 建议的读取方式 | 发送与审批边界 |
| --- | --- | --- |
| Codex CLI 交互会话 | 明确查询 cli，按用户授权筛选工作目录 | 桌面或终端正在持有的写入会话默认只读，不接管 |
| codex exec 批处理 | 单独选择 exec，用户明确允许后才展示指定作业 | 首期只展示状态和结果，不重跑脚本 |
| CodeTinue 创建或安全恢复的空闲会话 | 同一 App Server 连接订阅进度与完成事件 | 复核线程、目录、沙箱、期限和最后一轮后才提交。审批仅支持同一所有者的明确请求 |
| 同机其他账号、未授权工作目录 | 不枚举、不共享 | 不接受操作 |

[官方 App Server 文档](https://developers.openai.com/codex/app-server/)说明了会话发现、读取、恢复和回传审批的方法。建议使用子进程标准输入输出，按需调用 `thread/list`、`thread/read`、`thread/turns/list`。禁止将本机 App Server 或任意 Shell 暴露给手机。操作前检查 `thread/resume` 返回的真实状态，用 `turn/start` 启动新轮次，只有对应的 `turn/completed` 才确认完成。连接中断后仅查回执，不重新发送。首版不提供强制接管、打断或后台自动许可。

审批必须从同一所有者取得原始请求，绑定设备代次、原线程、轮次、请求和过期时间。只在可选项存在时显示「允许本次」或「拒绝本次」。取消可能中断整轮，不映射为拒绝。额外权限范围不明确时留在服务器处理。

## 本轮证据与缺口

- Go 通信程序可在 Mac 上交叉编译成 Linux amd64 和 arm64 静态 ELF。两者都依赖本机的授权与会话服务，单独运行不能完成配对。没有在 Linux 上执行或连接真机。
- 在 macOS 的隔离账户目录中，Codex CLI 0.180.0-alpha.5.1 配合本地模拟模型，创建两个新会话。此客户端创建的 stdio 会话标记为 vscode；批处理标记为 exec，默认列表不含它。显式指定 exec 后成功读到完成成果。不能依靠进程是否有界面推断来源。
- 当前 Mac 读取层固定查询桌面记录，直接复制会漏掉 CLI 和批处理。要实现独立 Linux 服务，还需替换 AppKit、LaunchAgent 相关假设及 Apple 媒体处理。首版可禁用媒体，先验证终端授权、结果读取和回执。持久运行可选 systemd 用户服务，需实测登出与重启行为。
- 现有 cc-live-4 绑定最长 30 分钟，不能直接当成服务器的长期授权。手机和服务端需协商主机身份、能力集合、独立授权代次和到期策略。没有协商能力的客户端只能拒绝或进入双方支持的低权限模式。服务器出口限制、跨网络直连或中继、撤销后重连、并发写入和真实 Linux 沙箱都仍需实测。

## English summary

A per-user Linux companion could pair from a trusted SSH terminal and run a local Codex App Server over stdio. The phone would not need an SSH key, a public shell, or an always-on Mac. Scope discovery by workspace and thread source. Keep active external writers and batch jobs view-only. Only an authorized owner may submit a follow-up or return a decision for its own live approval request.

The transport cross-compiles for Linux x86-64 and ARM64. We tested discovery and completed results with isolated macOS processes and a local fixture model. The Linux runtime, terminal pairing and phone-to-server experience still need implementation and testing.
