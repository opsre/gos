# 参与 GOS 开发

1. 阅读[项目指令](AGENTS.md)与[开发规范](docs/development/README.md)。用户使用说明见[文档索引](docs/README.md)。
2. 先搜索已有 Issue。报告缺陷时附版本、环境、脱敏复现步骤、预期和实际结果。不要在公开 Issue 中提交漏洞细节或真实凭据。
3. v2 工作先读[路线图](docs/cicd/roadmap.md)和[任务模板](docs/cicd/task-template.md)，确认依赖与验收。新功能、重构和修复分开评审。v2 按[独立重构决策](docs/decisions/002-v2-replacement.md)执行，说明替换范围、测试和恢复方案；新重大设计先评审。
4. 按[分支约定](docs/development/git.md)开发。后端启动见[配置说明](configs/README.md)，前端启动见[前端说明](frontend/README.md)。不要在共享实例或生产环境试跑。
5. 运行[适用测试](docs/development/testing.md)，核对文档与配置示例。按 [PR 清单](.github/PULL_REQUEST_TEMPLATE.md)写明影响、测试结果、风险及关联 Issue。

GitHub 网页使用的模板受默认分支影响。模板尚未在默认分支生效时，从本分支复制模板内容或用 API 填写；不要为启用模板而修改主线。
