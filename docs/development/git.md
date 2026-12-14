# Git 与任务协作

- 开始前运行 `git status -sb`、`git branch -vv`。v2 基线和子任务 PR 目标为 `codex/gos-v2`；如需新分支，基于已同步的开发分支创建，例如 `codex/p1-01-artifact-domain`。不要在默认分支上直接实施重构。
- 按任务选取文件暂存。检查 `git diff --cached --stat` 和 `git diff --cached --check`。个人 IDE 状态不入库；经评审的公共编辑器配置例外。
- 提交示例：`test(P0-01): 固定制品覆盖行为 (Refs #15)`。功能、测试、治理与无关格式化不要混在一个提交。
- 确认推送范围与 PR 目标；不强推、不改写已共享历史。交付后在 Issue 附证据与未覆盖项。合并主线、发版和生产上线分别确认。
