# P0-08 · 发布准入与事件

[任务](tasks.md) · [#22](https://github.com/opsre/gos/issues/22) · [发布时序](release-flow.md) · [派发与恢复](scheduling.md)

## v1 入口矩阵（代码追踪）

| 入口 | 主体和范围 | 审批与通知时点 | 可查证的记录 |
| --- | --- | --- | --- |
| 人工 Web | [页面 API](../../../frontend/src/api/release.ts#L479)走同一 HTTP 会话；按钮不是授权边界 | 提交、审批、取消和执行与 HTTP 一致；查看详情不等于批准或应当派发 | 发布单创建人、执行人、时间和审批记录，非独立浏览器审计 |
| HTTP API | [会话](../../../internal/interfaces/http/auth_middleware.go#L19)；[建单](../../../internal/interfaces/http/release_order_handler.go#L732)检查应用环境 release.create；[执行/构建/部署](../../../internal/interfaces/http/release_order_handler.go#L2265)检查可见性及 release.execute；[批量执行](../../../internal/interfaces/http/release_order_handler.go#L955)逐单检查 | [普通审批、取消](../../../internal/interfaces/http/release_order_handler.go#L2131)先检查可见性；[入口角色](../../../internal/interfaces/http/release_order_handler.go#L3567)分别为审批人或管理员、创建人或管理员；仍需用例允许。执行后按阶段触发 Hook | [单据、执行、步骤、普通审批和任务记录](database.md)，参数快照另查权限；没有证据表明所有被拒请求都写入统一审计表 |
| MCP | [令牌映射有效账户](../../../internal/interfaces/http/mcp_handler.go#L53)；[写工具](../../../internal/interfaces/http/mcp_write_tools.go#L80)复核建单、已有单可见性、应用环境执行权、创建者或审批人，批量逐项检查 | 复用发布用例，不单独派发通知。流程任务核对指定审批人；有工具不等于获授权 | [令牌审计](../../../internal/application/usecase/mcp_token_management.go#L209)、[工具 trace、状态与耗时](../../../internal/interfaces/http/mcp_handler.go#L255)及上述业务记录 |
| 定时 | [创建](../../../internal/interfaces/http/release_order_handler.go#L1575)检查可见性及 release.create；编辑和取消还检查预约创建人或管理员；[到期扫描](../../../cmd/server/main.go#L448)按预约创建人进入发布用例，此路径未见再次调用 HTTP 的 release.execute 授权 | [独立预约审批](../../../internal/application/usecase/release_order_schedule.go#L310)取模板快照；到期未批过期，已排期按阶段调用 Build / Deploy / Execute，仍受发布门禁。扫描本身不代表已发送通知 | [预约审批记录、状态与错误](../../../internal/application/usecase/release_order_schedule.go#L481)、[到期结果](../../../internal/application/usecase/release_order_schedule.go#L606)及发布执行 |
| 发布自动化 | [配置管理](../../../internal/interfaces/http/release_automation_handler.go#L166)用 release.automation.manage，不等同单据执行权 | [自动派发](../../../internal/application/usecase/release_automation.go#L969)调用发布用例，需审批时停止；执行 Hook 沿用同一逻辑 | [自动化日志](../../../internal/application/usecase/release_automation.go#L229)、单据及执行记录；切换时也要冻结后台入口 |

## 门禁与事件

- [流程快照](../../../internal/application/usecase/release_order_approval_flow.go#L196)未开始可跟随应用绑定，开始后保留；按环境、执行范围、构建与部署边界推进。[处理任务](../../../internal/application/usecase/release_order_approval_flow.go#L438)核对当前实例、任务、状态、审批人和已操作记录；拒绝终止推进，会签等待，不因一次通过跳过下一关。这里的去重检查不能证明并发下恰好一次。
- [Hook](../../../internal/application/usecase/release_order_hook.go#L239)匹配阶段、环境和结果条件，跳过也可能记为步骤成功。构建完成与发布后分开；[通知发送](../../../internal/application/usecase/release_order_hook.go#L547)检查配置、模板和响应。[通知及 Webhook 通知失败不阻断](../../../internal/application/usecase/release_order_hook.go#L352)不意味着缺失 Hook 快照或其他阻断检查可忽略。未发现每次拒绝、撤销或过期必发通知的保证。
- v2 把动作授权下沉到共用业务入口。预约和自动化在派发时重查有效身份、应用环境执行权、审批快照和资源；不能仅根据建单权限放行。记录真实主体、受托身份、来源、对象、快照摘要、决定、时间和关联 ID，拒绝也须脱敏可查。通知由已提交事件驱动，独立记录投递与失败，不能靠重新部署补发。

## 隔离验证与缺口

| 场景 | 本次断言 | v2 还需验证 |
| --- | --- | --- |
| 非审批人、拒绝 | 非名单操作报错；拒绝只有一次决定，到期不派发 | 各入口拒绝均无业务副作用，保留拒绝审计 |
| 重复或迟到 | 通过后重复审批、终态后再审批均被拒，记录不增长 | 并发重复审批、外部重复回调和乱序事件不重复推进，不复用旧尝试 |
| 撤销 | 已批预约取消后到期不派发 | 派发与撤销竞态只能有一个胜者；外部取消未知不能标成功 |
| 到期与通知 | 未批过期、正常到期构建、流程快照、失败 Hook、通知失败不反转发布结果 | 到期撤权、改输入重批、通知重放及无重复投递证据 |

```sh
go test -mod=readonly -count=3 -run 'ReleaseOrderSchedule|ApprovalFlow|ApprovalAutomatically|BeforeCDApproval|DispatchStartsCustomApproval|ReleaseAutomationBuildDeployStops|PostReleaseNotificationHookFailure|SyncFailedOrderExecutesPostRelease|MCPToolsVisibility|ReleaseOrderHandlerEnvironmentVisibility|CancelPendingOrder|ReleaseFlowBaselineSchedule' ./internal/application/usecase ./internal/interfaces/http
```

Windows amd64 / Go 1.25.14，33 个顶层测试三轮通过，含 [新增预约样例](../../../internal/application/usecase/release_order_gate_baseline_test.go)、[已有定时测试](../../../internal/application/usecase/release_order_schedule_test.go)、[审批流](../../../internal/application/usecase/release_order_approval_flow_test.go)与 [MCP 拒绝](../../../internal/interfaces/http/mcp_handler_test.go)。只验证顺序重放和隔离依赖，不代表真实通知送达、多实例抢占、端到端鉴权或审计完整性。
