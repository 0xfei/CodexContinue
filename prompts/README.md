# CodeTinue 正文下一步建议 / Next-step prompts

可选的中英文 Prompt，让 Codex 把下一步推荐写进正常回复，便于在手机查看、复制或编辑后发送。

- [中文 Prompt](next-step.zh-CN.md)
- [English prompt](next-step.en.md)

## 使用

1. 将对应文件中的指令发送到想远程使用的现有 Codex 会话。
2. 任务完成后，查看回复末尾的「下一步建议」引用块。
3. 自行在手机原输入框输入「同意」，或复制建议、修改后发送。仍遵守原会话的权限、发送和排队规则。

也可自行将指令追加到目标项目的 AGENTS.md；不要覆盖已有规则。使用此 Prompt 不需要额外安装或系统权限；手机查看仍需原有 CodeTinue 配对。

推荐来自回复正文，不是桌面灰字的读取结果，不保证与灰字逐字一致。模型可能遗漏格式；没有下一步时允许省略。仅展示推荐不代表执行，也不会增加新的授权或自动审批。

## Usage

Send the instruction in the chosen file to an existing Codex conversation. Read the final “Next step” blockquote on your phone. Type your reply yourself, or copy, edit and send the recommendation using the existing composer. Existing access checks and queue behavior apply.

You may manually append it to the target project's AGENTS.md without replacing existing rules. No additional installation or OS permission is required. These are suggestions in the reply body, not copies of desktop composer predictions; exact equality is not guaranteed. Model adherence is not guaranteed. Displaying a recommendation does not execute it or grant permission.

## 本机所有项目 / All local projects

将中文或英文指令追加到 Codex 全局 `~/.codex/AGENTS.md`，保留已有内容；不要为此创建覆盖文件。使用自定义 `CODEX_HOME` 时，应追加到该目录中的 AGENTS.md。更具体的项目规则仍可能覆盖全局规则。

新会话会加载全局规则。已打开的会话不保证自动刷新，可让该会话重新读取全局文件；必要时在当前任务结束后重开，不要中断正在执行的任务。其他电脑或远程服务器需分别配置。

Append either prompt to your global `~/.codex/AGENTS.md`, preserving existing content. If you use a custom `CODEX_HOME`, use its AGENTS.md instead. More specific project instructions may override global guidance. New sessions load the instructions; existing sessions may need an explicit reread or reopening after their current task. Configure other machines separately.
