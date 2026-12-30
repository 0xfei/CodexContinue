# CodeTinue for Linux

[简体中文](#zh) · [English](#en) · [预发布版 / Prerelease](https://github.com/0xfei/CodexContinue/releases/tag/v0.3.0-linux.4)

| `uname -m` | 安装包 / Archive | 校验 / Checksum |
| --- | --- | --- |
| x86_64 | [AMD64 · 8.3 MiB](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-linux.4/CodeTinue-0.3.0-linux.4-amd64.tar.gz) | [SHA-256](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-linux.4/CodeTinue-0.3.0-linux.4-amd64.tar.gz.sha256) |
| aarch64 | [ARM64 · 7.5 MiB](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-linux.4/CodeTinue-0.3.0-linux.4-arm64.tar.gz) | [SHA-256](https://github.com/0xfei/CodexContinue/releases/download/v0.3.0-linux.4/CodeTinue-0.3.0-linux.4-arm64.tar.gz.sha256) |

<a id="zh"></a>
## 在服务器上连接 iPhone

按 `LC_ALL`、`LC_MESSAGES`、`LANG` 的顺序选取首个非空值。中文环境显示简体中文，其他环境显示英文。查询状态时使用当前终端的语言。

**升级到第 4 构建** 请在旧终端按 Ctrl+C 停止共享，用新目录解压整包。不要混用两个版本的程序。升级后请重新扫码核码。

使用服务器上已登录 Codex CLI 的普通用户。另需支持 `cc-live-4` 的 CodeTinue iPhone App，需单独安装。无需 Mac、图形桌面、Go 或 Python。建议先用测试手机和不含敏感内容的项目，避免覆盖已有连接。

在可信、未录屏的 SSH 终端里，将两个对应文件下载到同一私有目录。**校验失败请停止。** 以下命令从下载目录执行。将最后一行的项目路径换成实际工作目录。

<a id="commands"></a>

```sh
(
  set -eu
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) echo "Unsupported architecture" >&2; exit 1 ;;
  esac
  name="CodeTinue-0.3.0-linux.4-$arch"
  sha256sum -c "$name.tar.gz.sha256"
  mkdir -m 700 "$name"
  tar -xzf "$name.tar.gz" --strip-components=1 -C "$name"
  cd "$name"
  ./codetinue doctor
  ./codetinue pair --project "$HOME/my-project"
)
```

1. 在两分钟内用 CodeTinue 扫码。确认终端上的目录和权限，核对两端完整确认码。相同才在终端输入后四位并回车。不符请按 Ctrl+C。
2. 保持前台进程运行。默认只读，展示指定工作目录最近 24 小时最多 16 个会话的进度或最新文字成果。子目录单独选择。其他终端的更新取决于 Codex 已保存的记录。
3. 一次连接一台手机，从启动起最长 30 分钟。按 Ctrl+C 或在同一用户、同一容器内的另一终端进入解压目录，运行 `./codetinue revoke`。用 `./codetinue status` 查看已授权设备、上次通信、授权到期时间和权限。编号仅用于本次授权。授权结束后重新运行配对命令。卸载前先停止共享，再删除解压目录。

### 可选权限

在解压目录中按需选择启动参数。变更权限前先结束原连接并重新核码。

```sh
./codetinue pair --project "$HOME/my-project" --allow-send
./codetinue pair --project "$HOME/my-project" --include-exec
```

- `--allow-send` 允许手机给已完成的空闲会话发送文字。仅用于没有其他写入者的可信项目。请求可能消耗额度或触发已配置的工具。断线后请先检查原会话，不自动重发。
- `--include-exec` 额外显示批处理结果。可与发送选项组合，批处理始终只读。
- Linux 预发布版暂不支持媒体预览、远程审批、无人值守长效连接或远程 Shell。需要审批时共享会停止，请回服务器核对。

### 查看进度和回复

1. 在手机打开一个进行中的任务，查看已记录的进度和历史。更新按进度消息显示，不逐字流式输出。
2. 以 `--allow-send` 配对后，选择这个项目中已完成的空闲会话，发送一条简短指令。请先用测试项目。新一轮开始时显示进行中，收到对应完成事件后可查看新成果。
3. 单个会话读取失败时，正常会话仍可用。项目列表读取失败时无法发送，下一次成功读取后恢复，无需在授权期内再次扫码。若 CLI 已退出，请检查服务器状态再重新连接。

### 排查

若二维码放不下，请用 UTF-8 终端，调小字号或放大窗口。保留 `codetinue` 和 `codetinue-host` 在同一目录。doctor 只检查组件和 CLI 是否可用。列表为空时检查项目路径、更新时间和批处理选项。网络需允许访问 Tailcat 目录和中继，不要对公网开放 Codex App Server 或转发 8879。

<a id="en"></a>
## Connect over SSH

The CLI checks `LC_ALL`, `LC_MESSAGES` and `LANG` in that order. The first nonempty value selects Simplified Chinese for Chinese locales and English otherwise. Each terminal can check status in its own language.

**Upgrading to build 4?** Stop sharing with Ctrl+C, unpack the entire new archive into a separate directory and pair again. Keep the client and its host on the same version.

Use the non-root Linux account that normally runs your signed-in Codex CLI. You also need a separately installed CodeTinue iPhone app supporting `cc-live-4`. No Mac, graphical desktop, Go or Python is required. Start with a spare device and a non-sensitive workspace.

1. Download the archive and checksum for your CPU from the table. In a private directory, run the [commands above](#commands) after replacing the project path. Stop if the checksum fails. Keep both executables together. The doctor command checks local components only.
2. Use a trusted UTF-8 terminal without recording. Enlarge it if needed. Scan the QR within two minutes, check the project and permissions, then compare the full codes. Type the last four characters only if both codes match. Otherwise press Ctrl+C.
3. Keep the process in the foreground. By default the phone can read progress and the latest text results from up to 16 recent threads in the exact project directory over the past 24 hours. Other clients’ progress depends on saved records.
4. To send follow-ups to eligible idle threads, start a new pairing with `--allow-send` only on a trusted workspace with no other writers. Messages may consume quota and invoke configured tools. Add `--include-exec` to show batch results, which always remain read-only. No remote approvals, media previews, unattended access or remote shell are provided.
5. A grant covers one phone for up to 30 minutes from startup. Press Ctrl+C or run `./codetinue revoke` in the extracted folder under the same user and container. Use `./codetinue status` to see the authorized device, last contact, expiry and permissions. The short ID lasts for one grant. Pair again after expiry. Stop sharing before deleting the extracted folder. Revocation cannot erase phone copies or undo submitted work.

Open an active task to see recorded progress and history. With `--allow-send`, select an idle completed test thread and send a short follow-up. Check the new turn and final result in the same conversation. A partial feed keeps readable threads available. If the list cannot be read, sending pauses until a successful refresh. A terminated CLI or expired grant requires a new pairing.

### 验证范围 / Test coverage

在隔离的 x86-64 Linux 上使用 Codex CLI 0.180.0、模拟手机、回环中继和合成模型验证了配对、原会话续接、两次连续进度更新及历史、成果、回执、重复提交保护和撤销。用合成 RPC 响应另测部分失败、读取恢复和旧操作失效。ARM64 仅构建及校验，真机跨网仍待验证。

The x86-64 integration test used Codex CLI 0.180.0 with a simulated phone, local relay and synthetic model. It covered pairing, two progress updates and history, results, signed follow-ups in the original context, receipts, replay rejection and revocation. Synthetic RPC responses separately verified partial reads, recovery and invalidation of stale actions. ARM64 was cross-built only. A real iPhone over a public network remains untested.

[Build](../BUILD.md) · [Architecture](architecture.md) · [Privacy](../PRIVACY.md) · [Tests](../linux/tests/README.md)
