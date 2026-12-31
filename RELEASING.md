# 桌面端版本检查

核对 Mac 应用的 `Contents/Resources/LICENSE`、Linux 安装包与源码 ZIP 中的 `LICENSE` 均与仓库的 [MIT 许可证](LICENSE) 一致。第三方声明独立保留。

## Linux 构建

0.1.0 仅提供 Linux 源码。按[构建说明](BUILD.md)复核白名单源码可独立构建，比较两个架构的归档摘要。核实第三方声明、终端权限披露、未覆盖的硬件及网络环境。单独运行[隔离测试](linux/tests/README.md)。预发布附件仅上传两个普通构建的 tar.gz 及对应 SHA-256，再核对公开附件摘要。禁止混入测试中继、Codex CLI、手机工程、账户数据或本地记录。

## Mac

Mac 与 Linux 仅维护 `cc-live-4`。Mac 正式版使用标签 `v0.1.0`，对应内部构建 21。

1. 同步递增 CFBundleVersion 和兼容旧安装器的 CodeTinueVersion，公开版本使用 CFBundleShortVersionString，核对中英文 README 的下载和校验链接、系统要求、授权范围与更新说明。只从独立仓库提交，排除手机源码、日志、用户路径、设备资料和签名材料。
2. 按[构建说明](BUILD.md)从干净检出目录验证编译、Go 测试、静态检查和合成索引恢复。核对内置资源、第三方声明与运行时许可。共享网关变更还要验证 Linux 两个架构。
   - 构建 21 使用 `pilot/live/desktop/build.py`。用同目录的 `test_gate.py` 检查长期配对、原会话续接、回执和防重复提交。用 `test_index.py` 验证建议提取与内部标记过滤。运行 `test_questions.py` 检查原题标识和过期处理。联调时确认有原宿主连接才能回答，独占会话的原题仍只读。普通文字作为下轮消息必须由用户明确选择，不能解除原题等待。确认富文本请求返回表格、附件位置和链接引用，旧版请求仍返回文件列表。比较构建前后的 Linux 独立源码 ZIP 摘要。
   - 运行包内回归 `test_detail.py`、`test_large.py` 、`test_timeline.py` 和 `test_compose.py`。确认支持 `timeline-1` 的手机能获取最新输入和输出，下拉只补一段，重启后只自动衔接 30 分钟内已核对的连续缓存。旧版继续使用既有详情。
3. 逐项核验 Developer ID、强化运行时、时间戳、Apple 公证日志、附票和 Gatekeeper。对最终 ZIP 生成 SHA-256，重新解压验签，确认应用与辅助程序属于同一团队。禁止发布本地临时签名或测试中继版本。
4. 将标签固定到已审查的提交。仅在获准后创建 GitHub Release，附件限公证 ZIP 和同名 .sha256。回读远端提交与标签，重新下载附件核对摘要。解压标签对应的 ZIP 与 tar.gz 源码包，核对构建号、补丁和源码与发布提交一致。
5. 记录实测平台及未验证项。另行验收干净系统上的安装、升级、真机扫码、切网恢复和撤销。公证不能替代真机验收。


## 构建 21 更新 / Build 21 update

- Verify compose-1 opt-in, image count/order and payload signatures, per-path model inheritance, FIFO order, independent editing/cancellation, encrypted recovery and no replay after an ambiguous handoff.
- Rebuild from the public source overlay. Private relay enrollment, device identifiers and certificate pins must be absent from the public app and repository.
- Preserve README.md and Linux inputs when publishing this Mac-only update. Compare the Linux source ZIP before and after the change.
- Update the existing 0.1.0 Mac ZIP and checksum after notarization. Move v0.1.0 to the reviewed source commit so both GitHub-generated source archives build 21. Confirm the downloaded assets and tag after upload.
