# 一条手机消息如何回到原会话

## Linux

[终端入口](../linux/main_linux.go)限定项目与选项，启动独立的 [Codex App Server 子进程](../linux/rpc_linux.go)，通过标准输入输出查询。通信组件沿用 [cc-live-4 网关](../pilot/live/mac/main.go)和[设备签名检查](../internal/guidance/guard.go)。[会话筛选与提交](../linux/feed_linux.go)只返回项目内的进度与成果。发送前复核原线程、轮次、结果版本和只读沙箱，先记录本次提交，再发送一次。只有对应的完成事件才确认成功。其他客户端可能并发修改会话，请勿在多端同时写入。

The Linux controller owns a private stdio Codex App Server. The shared gate verifies the device signature. The controller rechecks the workspace, thread, turn, revision and sandbox, records consumption and submits once. Only a matching completion event confirms success. There is no cross-client writer lock or offline resend.

## Mac

Mac 0.3.0（构建 2）使用 `cc-live-4`。安装包包含 Swift 界面、内置服务和 Go 通信程序。它不需要安装旧版 marketplace 插件。下表按用户操作列出可审查的入口。

| 阶段 | 实际行为 | 代码 |
| --- | --- | --- |
| 打开应用 | 验证目标身份，安装到个人应用程序目录或使用已有标准路径。菜单栏可找回窗口 | [Desktop.swift](../pilot/live/desktop/Desktop.swift) |
| 发起配对 | 本机生成临时邀请。手机扫码后两端显示确认码，用户主动允许才可领取。首次成功读取后显示已连接 | [本地服务](../pilot/live/desktop/service.py) · [协议](../pilot/live/wire/wire.go) |
| 获取进展 | 读取当前用户支持的、未归档的桌面记录，按轮次组织进展与成果。没有明确正文的完成项不支持发送 | [读取和媒体索引](../pilot/live/desktop/library.py) |
| 预览 | 按当前授权的引用读取。图片缩放和视频分段在 Mac 完成 | [图片](../pilot/live/Media.swift) · [视频](../pilot/live/Clip.swift) |
| 发送 | 由设备签署挑战。核验授权、动作、目标与期限。在本机恢复空闲原会话，确认轮次未变化并检查只读沙箱后请求开始下一轮 | [通信](../pilot/live/mac/main.go) · [动作检查](../internal/guidance/guard.go) · [桥接](../pilot/live/desktop/bridge.py) |
| 回执 | 通过同一线程的新轮次结束事件确认完成。传输成功不代表执行完成。断线后请先回电脑核对，不自动重发 | [App Server 客户端](../pilot/live/desktop/live_client.py) |
| 撤销 | 停止当前通道和待处理邀请。撤销不能回滚已送达的任务 | [窗口和进程生命周期](../pilot/live/desktop/Desktop.swift) |

## Limits

The app starts a private service with an embedded runtime. The phone receives references to eligible results. It cannot supply an arbitrary project path or raw Codex RPC. A request is bound to a specific result and checked again before submission. A matching completion event, rather than a queued request, determines completion. The approval handler only recognizes a fixed harmless diagnostic command. It does not provide general approval forwarding.

The bridge relies on a specific local desktop data format and the [Codex App Server](https://developers.openai.com/codex/app-server/). Codex updates may affect compatibility. Legacy read-only installs remain independent. Avoid manually editing their caches or transferring pairing files.
