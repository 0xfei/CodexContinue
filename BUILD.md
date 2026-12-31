# cc-live-4

按发布标签检出对应版本，再运行以下构建命令。`v0.1.0` 提供 Mac 构建 22 的安装包和 Linux 客户端源码。

Check out the matching tag before rebuilding a published artifact. Tag `v0.1.0` includes the Mac build 22 release and Linux sources. A build from main can differ from a previously published archive.

# 构建 Linux 客户端 · Build for Linux

[使用说明 / Setup](docs/linux.md)

开发者在仓库根目录使用 Go 1.27.5 和 Python 3.9+。首次构建需要下载 Go 模块。安装包包含两个静态 Linux 程序、说明和第三方声明，无需运行时 Python。用 `sh linux/build.sh amd64` 可只构建一种架构。

From the repository root, use Go 1.27.5 and Python 3.9+ to build both architectures. The first build needs module downloads. Packaging inventories the dependencies of both executables.

```sh
sh linux/build.sh
python3 -IB linux/source.py
```

输出位于 `dist/linux/`。Linux 专用源码 ZIP 按白名单生成，可解压到空目录重新运行相同构建命令。[隔离测试](linux/tests/README.md) 另用普通用户和仅回环的 Linux 环境。严禁分发 localtest 产物。

Outputs are in `dist/linux/`. Extract the Linux-only source ZIP into an empty directory to rebuild. Run the [integration lab](linux/tests/README.md) separately with a non-root user and loopback-only networking. Never ship localtest builds.

---

# 构建 CodeTinue 0.1.0 · Build the Mac app

普通用户可直接使用 [Mac 正式包](https://github.com/0xfei/CodexContinue/releases/tag/v0.1.0)。以下命令仅供开发者使用。Use an Apple silicon Mac with macOS 26+, Xcode, Go 1.27.5 and Python 3.9+. Start at the repository root. A clean temporary folder keeps this build separate from installed apps.

```sh
set -eu
work="$(mktemp -d)"
curl --fail --location --proto '=https' https://www.python.org/ftp/python/3.13.18/Python-3.13.18.tar.xz -o "$work/python.tar.xz"
sh pilot/live/desktop/runtime.sh "$work"
go test ./...
go vet ./...
python3 -IB pilot/live/desktop/test_gate.py
python3 -IB pilot/live/desktop/build.py "$work/output" --python-src "$work/Python-3.13.18"
python3 -IB pilot/live/desktop/test_index.py "$work/output/CodeTinue.app"
python3 -IB pilot/live/desktop/test_questions.py "$work/output/CodeTinue.app"
python3 -IB pilot/live/desktop/test_detail.py "$work/output/CodeTinue.app"
python3 -IB pilot/live/desktop/test_large.py "$work/output/CodeTinue.app"
python3 -IB pilot/live/desktop/test_timeline.py "$work/output/CodeTinue.app"
python3 -IB pilot/live/desktop/test_compose.py "$work/output/CodeTinue.app"
printf '%s\n' "$work/output/CodeTinue.app"
```

脚本核验 CPython 源包摘要，静态链接所需模块，生成品牌资源并编译 Mac 服务。首次构建要获取 Go 模块。构建只生成临时签名的本机应用，不安装或配对。不要关闭 Gatekeeper。正式包与本地构建的签名不同。

The runtime script checks the [official CPython source](https://www.python.org/downloads/release/python-31318/) digest before extraction. The build produces a locally signed app. It does not install or pair anything. Leave Gatekeeper enabled. Third-party notices are in `Contents/Resources/THIRD-PARTY-NOTICES.txt` and `PYTHON-LICENSE.txt`.

索引测试仅在临时目录中运行，使用合成会话和应用内的解释器，覆盖缺失的 WAL 辅助文件、锁竞争、权限错误、坏记录、空列表和读取恢复。测试不需要配对。

The index test runs a copy of the bundled service against a synthetic database in a temporary home. It does not pair or open your Codex database. The gate tests in `test_gate.py` use the same Mac source overlay as the app and run with the Go race detector. Never distribute a test build.

### Mac 构建 22 / Mac build 22

请使用上面的 `build.py` 构建 Mac 版。脚本依次应用[富文本补丁](pilot/live/desktop/rich.patch)、[配对与续接补丁](pilot/live/desktop/native.patch)、[问答补丁](pilot/live/desktop/questions.patch)、[会话详情补丁](pilot/live/desktop/detail.patch)、[大图续接补丁](pilot/live/desktop/large.patch)、[时间线补丁](pilot/live/desktop/timeline.patch)和[多图与队列补丁](pilot/live/desktop/compose.patch)，再通过 Go 的 `-overlay` 加载临时副本、[问答处理代码](pilot/live/desktop/questions.go.in)和[时间线读取代码](pilot/live/desktop/timeline_darwin.go.in)。构建22还自动追加[并发隔离补丁](pilot/live/desktop/concurrent.patch)。无需手动打补丁。直接编译共享包会漏掉 Mac 功能。

Use `build.py` to include all Mac features. It applies the eight patches above to temporary copies and adds the question and timeline handlers through a Go overlay. The shared source files stay unchanged.

核对版本 / Verify the build

```sh
info="$work/output/CodeTinue.app/Contents/Info.plist"
test "$(plutil -extract CFBundleShortVersionString raw "$info")" = 0.1.0
test "$(plutil -extract CFBundleVersion raw "$info")" = 22
test "$(plutil -extract CodeTinueVersion raw "$info")" = 22
```

`test_questions.py` 使用构建产物中的服务脚本和合成问题，检查同名题目、电脑抢先回答、原轮结束、过期、权限和重复提交。无需配对。普通桌面独占会话仍需在电脑上回答。

`test_questions.py` runs the bundled scripts against synthetic questions. It checks question identity, answers submitted first on the computer, turn changes, expiry, permissions and duplicate replies. No pairing is required. Questions in desktop sessions without a shared connection must be answered on the computer.

`test_detail.py` 检查输入、进展和原会话续接。`test_large.py` 验证大型会话中的权限缓存和失效条件。`test_timeline.py` 使用构建产物内的服务和临时数据检查同轮追加、图片、历史连续性、服务重启及授权隔离。

Run `test_detail.py` to verify prompts, progress and follow-ups in the original thread. `test_large.py` tests permission caching and invalidation for large sessions. `test_timeline.py` checks same-turn additions, images, continuity, restarts and grant isolation using the bundled service and synthetic data.

## 界面语言验证 / Language checks

运行 `python3 -IB pilot/live/desktop/render.py "$work/screens" en zh-Hans zh-Hant fr`，在临时目录检查中英文窗口和英文回退。使用模拟设备，不改变系统语言。

The renderer uses a simulated device and per-process language settings. It does not start pairing or change your system preferences.


### 构建 22 的组合验收 / Build 22 verification

Mac 新增可选的 compose-1。只在查询成功后开放按路径的模型目录、最多四图输入和每会话最多八项 FIFO。图片每张 384 KiB、总 1 MiB，签名覆盖顺序、模型和推理强度。独占桌面排队继续继承原模型。旧版手机保持原来的单图和单项排队行为。

The optional compose-1 capability adds a live model catalog, up to four ordered JPEGs and up to eight queued messages per thread. Each image is limited to 384 KiB and a request to 1 MiB. Signatures bind image order, model and effort. Queues on an exclusively owned desktop thread inherit its model. Older phones retain the existing single-image, single-item flow.

Mac-only overlays keep the Linux build inputs unchanged. Run the queue, signature and storage tests with the same overlay as the app.

```sh
python3 -IB pilot/live/desktop/test_gate.py
```

模型目录不可用时不硬编码模型。先前已向宿主提交而结果不明的消息不自动重放。配套 iPhone 负责 Prompt 优先缓存、进展逐页和输出分段保存，Mac 安装包不包含手机源码。后台网络可用性由 iOS 决定，回到前台恢复补缺。

Unavailable catalogs do not produce guessed model choices. Ambiguous submissions are never automatically replayed. Prompt-first caching and segmented progress/output storage belong to the compatible iPhone app, whose source is maintained separately. iOS controls background networking; missing content is retried on return to the foreground.


### 构建22：并发与后台读取 / Concurrent reads

构建脚本自动应用 concurrent.patch；同一会话保持FIFO，不同会话协商后最多四个并行。UUID挑战和回执独立；不确定提交不自动重放。完成保留已公开进展，真实短执行状态不包含命令、工具参数或私有推理。模型目录、视频探测和媒体转换后台化；媒体未完成回notReady，需兼容手机做低优先有界重取。转换输出缓存最多8MiB，不新增Mac磁盘媒体缓存。

The build applies concurrent.patch automatically. Negotiated clients can run up to four independent threads, with per-thread FIFO and per-command receipts. Ambiguous submissions are never replayed. Completed timelines retain public progress; activity metadata excludes commands, tool arguments and private reasoning. Catalog and media work run in bounded background workers. Compatible phones retry the explicit read-only notReady state. Converted output is capped at8MiB in memory.

Run test_multiplex.py, test_realtime.py, test_media_priority.py and test_send_reasons.py with the built CodeTinue.app path, in addition to the existing bundle regressions. These use isolated synthetic data; they are not cellular or native Remote performance comparisons. Cold startup and slow filesystem operations do not guarantee a five-second bound.
