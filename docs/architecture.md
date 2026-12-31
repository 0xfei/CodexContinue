# 一条手机消息如何回到原会话

## Linux

[终端入口](../linux/main_linux.go)限定项目与选项，启动独立的 [Codex App Server 子进程](../linux/rpc_linux.go)，通过标准输入输出查询。通信组件沿用 [cc-live-4 网关](../pilot/live/mac/main.go)和[设备签名检查](../internal/guidance/guard.go)。[会话筛选与提交](../linux/feed_linux.go)只返回项目内的进度与成果。发送前复核原线程、轮次、结果版本和只读沙箱，先记录本次提交，再发送一次。只有对应的完成事件才确认成功。其他客户端可能并发修改会话，请勿在多端同时写入。

The Linux controller owns a private stdio Codex App Server. The shared gate verifies the device signature. The controller rechecks the workspace, thread, turn, revision and sandbox, records consumption and submits once. Only a matching completion event confirms success. There is no cross-client writer lock or offline resend.

### Linux 第 4 构建 · cc-live-4

终端核码通过后才查询项目。单条记录或轮次读取失败时，正常行以 `Mode=partial` 返回。项目列表请求被拒绝时，仅对该读取再尝试一次。整次读取失败时，已配对的手机收到 `readFailed`，旧成果引用失效。首次连接遇到读取失败仍可取得无操作的限时授权。授权继续有效时，下一次成功读取会返回新版本。只有明确的空列表才表示没有可见任务。CLI 进程退出或请求超时终止连接时，需要重新配对。

Linux queries Codex App Server over private stdio. The controller fetches tasks after confirmation and retries a rejected list request once. The phone can distinguish a partial feed, a failed read and a genuine empty list. A failed read invalidates result references without erasing receipts. A successful read produces a fresh revision. The controller never retries a send automatically.

[Linux 设备状态](../linux/devices.go)通过本地套接字查询。Linux 显示本次授权的随机短编号、最后通信和到期时间。查看不会延长授权。超过一分钟没有通信时显示「暂未响应」，手机可能在后台。

## Mac

Mac 0.1.0（构建 15）使用 `cc-live-4`。安装包包含 Swift 界面、内置服务和 Go 通信程序。仅维护该协议。下表按用户操作列出可审查的入口。

| 阶段 | 实际行为 | 代码 |
| --- | --- | --- |
| 打开应用 | 验证目标身份，安装到个人应用程序目录或使用已有标准路径。菜单栏可找回窗口 | [Desktop.swift](../pilot/live/desktop/Desktop.swift) |
| 发起配对 | 本机生成临时邀请。手机扫码后两端显示确认码，用户主动允许才可领取。首次读取即使遇到索引故障也可完成核码连接 | [本地服务](../pilot/live/desktop/service.py) · [协议](../pilot/live/wire/wire.go) |
| 获取进展 | 读取当前用户支持的、未归档的桌面记录，按轮次组织进展与成果。没有明确正文的完成项不支持发送 | [读取和媒体索引](../pilot/live/desktop/library.py) |
| 预览 | 按当前授权的引用读取。图片缩放和视频分段在 Mac 完成，兼容手机可请求原文件分块或受支持的 HTTPS 链接 | [图片](../pilot/live/Media.swift) · [视频](../pilot/live/Clip.swift) |
| 发送 | 由设备签署挑战。核验授权、动作、目标与期限。空闲会话在只读沙箱复核后续接。桌面仍持有已完成的会话时，按原权限和轮次尝试[交给原宿主](../pilot/live/desktop/native.patch) | [通信](../pilot/live/mac/main.go) · [动作检查](../internal/guidance/guard.go) · [桥接](../pilot/live/desktop/bridge.py) |
| 回执 | 通过同一线程的新轮次结束事件确认完成。传输成功不代表执行完成。断线后请先回电脑核对，不自动重发 | [App Server 客户端](../pilot/live/desktop/live_client.py) |
| 撤销 | 停止当前通道和待处理邀请。撤销不能回滚已送达的任务 | [窗口和进程生命周期](../pilot/live/desktop/Desktop.swift) |

### 已完成成果预览 / Formatted results

已授权的兼容手机可在 `files` 请求中设置 `Rich=true`。[Mac 网关](../pilot/live/desktop/rich.patch)将请求转为 `markdown-1`，[服务](../pilot/live/desktop/bridge.py)返回 Markdown、附件列表和链接引用。原请求仍返回文件列表。明确标为下一步的引用可作为建议草稿。Mac 会过滤内部可视化标记，不读取桌面输入框的灰色占位提示。完整网页地址由手机按引用另行请求，Mac 不预取网页。成果版本变化后旧引用失效。

A paired phone with view access can request rich text for a completed result. The Mac preserves headings, emphasis, tables and attachment positions. The phone can resolve an HTTPS link separately while the result is current. Older clients still receive the original file list.

### 长期配对与原生直连 / Pairing and direct follow-ups

[长期授权](../pilot/live/mac/remember.go)通过设备签名恢复。Mac 用[钥匙串](../internal/livegrant/keychain_darwin.go)保存授权材料，独立本机标记区分安装。在 Mac 核码确认新增长期配对时，一次授予查看、续接、向开发会话追加需求和沿用原自动审批设置的权限。已有授权按保存的范围恢复。临时配对不保留。每次恢复后先刷新状态，旧挑战失效。

[原生直连](../pilot/live/mac/desktop_darwin.go)只尝试当前用户已有的本机服务。提交前复核原进程、线程、工作目录、权限配置、轮次和设备签名。无法确认、原服务独占或权限不受支持时保持锁定。只发送一次带有 `expectedTurnId` 的 `turn/steer`。不接管会话，不排入下一轮。回执 `accepted` 仅表示原宿主已接收。

The Mac stores the grant in Keychain and verifies device proof on reconnect. New persistent pairings authorize viewing, continuing completed threads, sending to active development threads and reusing the original automatic review settings in one confirmation. Existing grants keep their saved scope. Direct follow-ups require an accessible original App Server. The host rechecks the active turn and submits once. An accepted receipt confirms delivery only. No hooks or MCP plugin are installed.

### 原题问答 / In-turn questions

长期配对的兼容手机通过 `question-1` 获取运行中会话的[题目与选项](../pilot/live/desktop/questions.py)。每题最长显示 15 分钟。回答前，Mac 复核设备授权、当前会话、轮次、问题标识和选项所属的题目。手机主动提交后，[问答处理代码](../pilot/live/desktop/questions.go.in)与[Mac 补丁](../pilot/live/desktop/questions.patch)将签名答案交给原宿主。`accepted` 表示原宿主已接收。回执不明时只查询原提交，不自动重发。无法连接原宿主时仅显示问题。

Compatible iPhones can display questions and choices from the active turn for up to 15 minutes. The Mac checks the device grant, thread, turn and question before sending a signed reply to the original host. Without that connection, questions are read-only. Replies never start another turn, enter the queue or grant approval.

### 已完成会话续接 / Completed threads

桌面仍持有原会话时，Mac 复核授权和最后一轮，再通过[原生队列](../pilot/live/desktop/next_turn.py)提交一次。此路径的 `accepted` 表示已接收，`started` 表示已开始，`completed` 表示已完成。`notSent` 可在核对后手动再发，`unverified` 需先检查原会话。Mac 不自动重发。

If the desktop still owns the completed thread, the Mac checks access and the last turn before submitting once. On this path, `accepted` confirms receipt, `started` confirms a new turn and `completed` confirms completion. After `notSent`, the user can submit again. Check the original thread after `unverified`. There is no automatic retry.

### 排队到下一轮 / Queue for the next turn

长期配对的手机协商 `queue-1`，签名后可排队、替换或取消。[本机队列](../pilot/live/mac/queue_darwin.go)在[加密保存](../pilot/live/mac/outbox_darwin.go)后才确认。当前轮正常完成后，Mac 在原操作期限内复核绑定、权限和轮次，再尝试一次。已交接但结果不明时不会重发。原宿主仍占用线程时，[原生队列](../pilot/live/desktop/next_turn.py)需要开发会话授权，使用自动审核时还需具备沿用原设置的权限。最后检查与提交之间可能有其他写入，请避免同时在桌面提交。

Queueing is explicit. The Mac checks the signed action, stores it locally and waits for normal completion. It rechecks the thread and permissions before handoff within the original time limit. An active desktop owner requires development access and, when applicable, consent to reuse automatic review. A desktop submission can still race the final check. An uncertain handoff is never retried automatically.

## Mac 索引故障与恢复 / Mac index recovery

[读取器](../pilot/live/desktop/library.py)在 1.5 秒重试预算内最多尝试四次。活跃库按 SQLite 只读模式处理 WAL。仅当两份辅助文件都缺失并通过稳定性检查时，才借助[原生运行时](../pilot/live/desktop/Runtime.c)读取已分离的临时克隆。无法安全读取时等待下一次请求。

| 读取状态 | 手机收到的响应 | 操作 |
| --- | --- | --- |
| 部分会话不可用 | `ok`，`Mode=partial`，只含正常行 | 正常行保留原权限。进入和退出此状态时更新版本 |
| 整库不可读或所有行异常 | `readFailed`，无 View | 清除待签操作，拒绝发送，不把旧列表当成新数据 |
| 核码时索引不可用 | `paired`，`Mode=readFailed`，仅保留有效授权 | 不可操作。恢复后沿用原授权和到期时间 |
| 成功读取且没有任务 | 正常空列表 | 可清空手机列表 |

A failed read never means an empty feed. Partial results contain only healthy rows. The gateway rejects stale submissions on index failure and keeps the original grant until expiry or revocation. Successful recovery refreshes the revision. [Synthetic regression test](../pilot/live/desktop/test_index.py)

## Limits

The app starts a private service with an embedded runtime. The phone receives references to eligible results. It cannot supply an arbitrary project path or raw Codex RPC. A request is bound to a specific result and checked again before submission. A matching completion event, rather than a queued request, determines completion. The approval handler only recognizes a fixed harmless diagnostic command. It does not provide general approval forwarding.

The bridge relies on a specific local desktop data format and the [Codex App Server](https://developers.openai.com/codex/app-server/). Codex updates may affect compatibility. Legacy read-only installs remain independent. Avoid manually editing their caches or transferring pairing files.


### Mac compose-1

兼容手机先查询当前可见行的 compose-1 能力。模型和强度来自实际宿主目录，只有支持的原宿主路径可选；独占桌面排队沿用原会话模型。每条消息可带最多四张压缩图片，签名覆盖图片顺序、摘要和模型参数。已授权的 Mac 可按会话保存最多八条 FIFO 消息，每条拥有独立回执，可在交接前分别修改或取消。原服务确认前项对应的新轮完成后才推进下一项，未知或冲突状态暂停，不能通过反复覆盖单项队列模拟。

A compatible phone queries compose-1 for a currently visible thread. Model choices come from the actual host catalog and are enabled only for supported direct-host paths. Queues on exclusively owned desktop threads inherit their model. Each message supports up to four compressed images, with their order, hashes and model options covered by the signature. The Mac supports up to eight FIFO messages per thread, with independent receipts and edits/cancellation before handoff. Later messages proceed only after the original service confirms the prior message completed its own new turn. Unknown or conflicting state pauses delivery.
