# 文档维护

- 公共入口是 [docs 索引](../README.md)。当前用户说明放 docs，专项工程约定放 development，版本说明放 releases，v2 计划放 cicd，历史材料放 archive。架构取舍登记在[决策索引](../decisions/README.md)。
- 项目级 AI 指令只在[根文件](../../AGENTS.md)维护，其他工具入口引用它；产品运行时提示词是另一个模块，不要混用。
- 只用仓库相对链接，不用本机绝对路径、临时截图路径或编辑器专属行号语法。示例采用占位符，不记录生产数据。移动文件同时更新引用。
- 已发布、已验证、设计中、历史记录分别标注。GitHub Issue 跟踪任务状态，不在多份文档手工同步百分比。
- 运行 `node --test tests/repository-governance.test.mjs`。自动检查不代替人工复核命令、版本、分支和外部链接。
