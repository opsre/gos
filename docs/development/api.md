# HTTP 与 MCP

- 先核对路由、请求结构与用例，再更新 [OpenAPI](../swagger.yaml)、前端类型及受影响的 [MCP 工具](../mcp-release-guide.md)。新增接口说明必填项、默认值、分页上限、枚举、错误及兼容策略。
- 入口验证身份与资源范围，复用同一业务校验。批量写入先核对全部授权，明确部分成功语义；区分仅创建与真实执行。
- 对重复请求、并发更新、无权限、缺失资源和错误状态编写测试。返回最小必要信息，凭据使用引用；AI 调用者没有额外特权。
- 修改 Swagger 注释时，在仓库根目录用项目兼容的 swag 执行 `swag init -g cmd/server/main.go -o docs --parseInternal`，核对生成的 docs.go、swagger.json、swagger.yaml，不混入无关重写。
