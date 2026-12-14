# Go 后端补充规则

与[根指令](../AGENTS.md)一起使用。先沿 HTTP / MCP → 应用用例 → 领域接口 → 基础设施追踪现状，再确定最小修改范围。

- 领域层不依赖 Gin、SQL 或厂商客户端。通用调度逻辑不要直接触发 Jenkins 或 ArgoCD。v2 按新契约替换旧入口，不要求双写、兼容适配器或保留旧派发器。
- 权限与输入校验不能仅靠 UI。判断能否执行要考虑应用、环境、审批和调用者；外部提交结果未知时不能盲目重发。
- SQL 改动同时考虑 MySQL 与 SQLite、升级与恢复。API 改动核对文档、前端类型及 MCP 行为。
- 对改动的 Go 文件执行 gofmt，优先运行受影响包测试，跨模块运行 `go test ./...`。使用临时数据库和假客户端。

参见[后端](../docs/development/backend.md)、[数据库](../docs/development/database.md)、[API](../docs/development/api.md)、[安全](../docs/development/security.md)。
