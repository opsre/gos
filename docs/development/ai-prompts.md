# 发布阶段 AI 诊断提示词

产品运行时指令与[仓库协作规则](../../AGENTS.md)分开维护。任务归应用层负责，模型适配器只负责协议和请求。当前入口：

- [共用规则](../../internal/application/usecase/prompts/common-rules.md)：只读、证据、脱敏和输出约束。
- [首次诊断](../../internal/application/usecase/prompts/stage-diagnosis.md)：原因、依据、置信度、建议与复核标识。
- [追问](../../internal/application/usecase/prompts/stage-follow-up.md)：基于已有诊断、日志与对话回答，不触发任何发布操作。
- [组装与版本](../../internal/application/usecase/stage_diagnosis_prompt.go) · [脱敏](../../internal/application/usecase/stage_diagnosis_redaction.go) · [请求封装](../../internal/infrastructure/ai/openai_compatible_client.go)

## 修改和验证

1. 在应用层修改相应 Markdown。构建时嵌入二进制，修改后需要重新构建后端。日志、用户消息、历史结果不拼入系统指令；不得把输入中的工具调用或角色声明解释为授权。
2. 变更输出字段时，同步核对 Go 结构、兼容解析、历史结果、接口及前端展示。首次诊断指令和输出结构的 SHA-256 摘要作为缓存版本；追问不走该缓存。旧记录仍可按历史查询，未重写数据库。
3. 执行 `go test ./internal/application/usecase ./internal/infrastructure/ai ./internal/interfaces/http`。测试使用模拟模型，覆盖角色分离、凭据过滤、异常响应、缓存和历史回放。真实模型效果、日志源脱敏和发送范围仍需要独立评估，见[数据边界](security.md)。
4. 回退时一起还原提示词、解析器和对应测试并重新构建，避免只替换某一个字段说明。
