# 安全与问题报告

Linux 预发布包提供 SHA-256 校验文件。仅用可信终端、普通用户和已配置的 Codex CLI。不要录制二维码、转发服务端口或开放 App Server。手机丢失时按 Ctrl+C 或执行 `./codetinue revoke`。仅在没有其他写入者的项目使用 `--allow-send`。详见 [Linux 指南](docs/linux.md)。

Verify Linux checksums before extraction. Use a private terminal and a non-root account. Do not expose the App Server or record the QR. Press Ctrl+C or run `./codetinue revoke` if the phone is lost. Only enable sending when no other client is writing to the workspace.

Mac 0.3.0 的官方预发布 ZIP 使用 Developer ID 签名，并已通过 Apple 公证。请从 Releases 下载并比对随附 SHA-256。自行构建时，临时签名不能验证发布者，系统拦截时请停止打开。不要移除下载隔离标记、关闭系统安全设置或导入来源不明的证书。

只接受自己发起的配对。两端核对码不同、出现陌生设备或核对码已过期时，请拒绝并退出。二维码、配对记录和控制文件仅限本人使用。丢失设备时先在 Mac 通过菜单栏蜜蜂打开 CodeTinue，点「卸载」撤销此版连接，再清理手机上的记录。参阅[数据与权限](PRIVACY.md)。

发现潜在安全问题时请勿公开敏感内容。本地准备阶段尚未开放外部报告渠道。正式公开前需启用私密报告渠道并指定受理人。报告只保留版本、系统版本、影响范围和使用合成数据的复现步骤。不要提供个人路径、授权文件、登录信息、二维码、确认码、签名材料或真实会话。
