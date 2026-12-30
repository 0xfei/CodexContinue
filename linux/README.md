# CodeTinue for Linux

在可信的 SSH 终端运行，无需 Mac、桌面环境、Go 或 Python。使用已有 Codex CLI 的普通用户和配置，先确认该用户能在项目中运行 Codex。此版本使用 cc-live-4，需要兼容的 iPhone 客户端。真机跨网尚待验证，建议先用测试设备和非敏感项目。

**升级到 0.3.0-linux.4** 请先在旧目录运行 `./codetinue revoke` 或按 Ctrl+C，确认共享已停止。将新包解压到新目录，两个程序要来自同一版本。重新配对时默认只读。

终端按 `LC_ALL`、`LC_MESSAGES`、`LANG` 顺序选择显示语言。中文环境显示简体中文，其他环境显示英文。查询授权时以当前终端为准。

## 开始使用

用 `uname -m` 查看服务器架构。x86_64 选 amd64，aarch64 选 arm64。将对应压缩包和校验文件传到该用户的私有目录，以下示例为 amd64。

```sh
sha256sum -c CodeTinue-0.3.0-linux.4-amd64.tar.gz.sha256 &&
mkdir -m 700 CodeTinue-0.3.0-linux.4-amd64 &&
tar -xzf CodeTinue-0.3.0-linux.4-amd64.tar.gz --strip-components=1 -C CodeTinue-0.3.0-linux.4-amd64 &&
cd CodeTinue-0.3.0-linux.4-amd64 &&
./codetinue doctor &&
./codetinue pair --project "$HOME/my-project"
```

把 my-project 换成真实项目目录。保留两个可执行文件在同一目录。doctor 只检查组件和 Codex CLI 是否可找到。若终端太小，请调小字号并重新运行。使用 UTF-8 终端，避免录屏、日志和共享终端。

用 iPhone 上的 CodeTinue 扫码，两分钟内核对两端确认码，在终端输入确认码的后四位并回车。核对不符立即按 Ctrl+C。共享从启动算起最多 30 分钟，一次一台手机。请保持 SSH 前台进程运行。退出、断线导致进程终止或到期后都需重新配对。不要用日常已绑定手机覆盖已有连接。

## 管理与权限

- 默认只读。按项目实际工作目录精确匹配，展示最近 24 小时内最多 16 个会话的最新进度或文字成果。不会递归包含子项目。其他终端的实时状态取决于 Codex 已写入的记录。
- 如需向空闲会话发送文字，在启动时加 `--allow-send`。请确保项目没有其他写入者。客户端恢复原会话并检查目录、来源、沙箱、最新轮次和结果版本。每次发送需要签名，消息会交给该服务器配置的模型。代码执行沙箱为只读，仍可能调用配置的工具、产生费用。请只在可信配置中使用。遇到需要审批的请求会停止共享，回到服务器核对。没有离线重发、自动批准或远程 Shell。
- 要查看 codex exec 的批处理记录，另加 `--include-exec`。批处理始终只读。这里没有媒体下载、远程审批和长效授权。
- 在原终端按 Ctrl+C，或在同一台服务器、同一用户的另一个终端里进入相同目录，运行 `./codetinue status` 查看已授权设备、上次通信、到期时间和权限，`./codetinue revoke` 停止共享。若使用容器，两终端应位于同一容器内。停止后可直接删除解压目录。已提交的工作和手机缓存不会随撤销删除。

## 任务更新

运行中的任务按已记录的进度刷新，手机可查看最近的进度历史。单条会话不可读时，其他可用会话仍会显示。任务列表暂时不可读时暂停发送，连接仍有效时下次读取可恢复。若 CLI 退出、审批导致共享停止或授权到期，请先核对原会话，再重新配对。不要重复提交结果未知的消息。

## 数据与网络

手机可看到项目名、会话名、时间、进度和最新文字成果，可能保存在手机。不会发送整段聊天、工具输出或登录文件。会隐藏部分常见凭据、网址和代码块，无法保证识别所有敏感内容。只共享允许手机看到的项目。Codex 仍按自身设置保存会话。CodeTinue 使用私有临时目录存放控制套接字和防重复提交的摘要，正常退出清除本次授权数据。

通信组件使用 Tailcat 的目录和加密连接，必要时经公共中继。需要出站联网，网络服务可看到连接元数据。无需开放 App Server、SSH 之外的管理端口或转发 8879。请勿将二维码、终端截图和确认码发给他人。

## Quick start

The CLI uses the first nonempty value of `LC_ALL`, `LC_MESSAGES` and `LANG`. Chinese locales use Simplified Chinese. Other locales use English. Each terminal can check status in its own language.

Use the archive for your CPU and a non-root account with an existing Codex CLI login. Verify the checksum, extract both binaries together, then run the commands above with your project path. Scan the QR in CodeTinue on iPhone and compare the codes before confirming. Keep the trusted SSH terminal open. Ctrl+C or `./codetinue revoke` ends the grant. Read-only by default. Only enable `--allow-send` on a trusted project with no concurrent writers. Batch jobs require `--include-exec` and are always read-only. A grant lasts up to 30 minutes. Live phone connectivity has not yet been tested.

Run `./codetinue status` in another terminal as the same user to see the authorized device, last activity, expiry and permissions. The short ID lasts for one grant.

To upgrade, stop sharing, extract both executables into a new directory and pair again. With `--allow-send`, you can send a signed follow-up to an eligible idle conversation. A failed read blocks sends until a successful refresh. One unreadable conversation need not hide the others. Check the original conversation before retrying a message with an unknown outcome.
