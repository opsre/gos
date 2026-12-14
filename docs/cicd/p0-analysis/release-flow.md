# P0-02 · 发布场景与外部提交次数

[任务 #16](https://github.com/opsre/gos/issues/16) · [P0 索引](tasks.md) · [制品记录的限制](artifact-baseline.md) · v1.3.7 发布代码，开发分支 a4f5a649

**执行请求被接受、Job 已提交、制品可部署、部署已生效是四件事。** 下表记录 v1 实现，不是 v2 兼容合同。状态取自存储的 OrderStatus，不是前端业务状态标签。

## 场景矩阵

[HTTP](../../../internal/interfaces/http/release_order_handler.go#L74) 的相对动作挂在 POST /release-orders/:id 下。[MCP](../../../internal/interfaces/http/mcp_write_tools.go#L245) 复用相同用例。[新测试](../../../internal/application/usecase/release_order_baseline_test.go)从已落库的待执行单开始：SQLite 内存库、每种 scope 一个模拟 Jenkins Job，无模板参数、无 Hook、无控制台、无制品记录。CI/CD 列只计 TriggerBuild 写调用（不含查询、预检及内部 Stage），每次外部任务下一轮返回结果，额外轮询检查是否重复。

| 入口、输入 | 制品或版本来源 | CI / CD | 结果与证据 |
| --- | --- | --- | --- |
| Create：模板、绑定、环境、参数 | 参数快照，不等于选品 | 0 / 0 | [静态](../../../internal/application/usecase/release_order.go#L432)：保存订单和执行单元；未派发 |
| execute：CI + CD | 本例没有登记制品 | 1 / 1 | 实测依次提交，success |
| execute：只有 CI | 纯构建，未读取产出 | 1 / 0 | 实测 success；同单改用 build 则拒绝，见[已有测试](../../../internal/application/usecase/release_order_segmented_test.go#L49) |
| execute：只有 CD | 本例没有制品或 CI 执行 | 0 / 1 | 实测 success；不证明可以按摘要选品 |
| build：CI + CD；再 deploy | 同单上下文，不是新部署单 | 1 / 0，再 0 / 1 | 实测 built_waiting_deploy，重复同步不派 CD；手动继续后 success |
| execute：CI 失败 / CD 失败 | 无 | 1 / 0 或 1 / 1 | 实测 failed；CI 失败则 CD skipped |
| schedule：到期执行整单 | 复用目标订单 | 1 / 1 | 实测到期前、到期、再扫分别受理 0、1、0 次；调度返回时尚未提交 Job，最终 success |
| 整单图审批：等待、拒绝或通过 | 同单，非摘要审批 | 等待或拒绝 0 / 0，通过 1 / 1 | 实测 pending_approval → rejected 或通过后自动续跑至 success |
| rollback：ArgoCD 来源单 | 当前模板 CD 绑定 + 来源单 Helm 快照 | 0 / 1 个逻辑 CD | [两份快照实测](../../../internal/application/usecase/release_order_argocd_rollback_test.go#L170)：2 次 ApplyValuesRules、2 次 Sync，进入健康检查；未验证多目标全部健康 |
| replay：Jenkins 来源单 | 旧参数及当前模板，非历史内容证明 | 创建 0 / 0；执行可为 0 / 1 或 1 / 1 | [已有测试](../../../internal/application/usecase/release_order_recovery_test.go#L433)验证失败 CD 有参数时只建待执行 CD；执行次数按绑定推导，结果依赖新执行 |

## 两段时序

```mermaid
sequenceDiagram
    participant U as HTTP / MCP / 定时
    participant G as 发布用例
    participant R as 存储
    participant T as 跟踪器
    participant J as 模拟 Jenkins
    U->>G: execute / build / deploy
    G->>R: 预检、审批、并发检查
    alt 等待流程审批
        G-->>U: pending_approval，无外部提交
    else 准入
        G->>R: 更新订单及执行人
        G-->>U: 已受理
        T->>R: 读状态、取锁、认领 pending
        T->>J: TriggerBuild
        J-->>T: 队列地址
        T->>R: 保存队列地址
        T->>J: 后续轮询队列、构建结果
        alt CI 失败
            T->>R: 跳过后续执行，收尾
        else CI 成功
            T->>R: 尝试登记日志 URL、执行构建后 Hook
            alt 分段或 CD 前门禁
                T->>R: 等待部署或审批
            else 连续且有 CD
                T->>J: 认领后提交 CD，继续跟踪
            end
        end
    end
```

```mermaid
sequenceDiagram
    participant U as 调用者
    participant G as GOS
    participant R as 订单与快照
    participant X as GitOps / ArgoCD
    U->>G: 指定来源单创建 rollback
    G->>R: 读取来源与当前模板，创建新 CD 单
    G-->>U: 新单 ID
    U->>G: 执行新单，通过门禁
    loop 来源部署快照
        G->>X: 应用 Values 规则
        G->>R: 保存本次快照
    end
    loop 同步目标
        G->>X: 请求同步分支
    end
    G->>X: 后续跟踪同步与健康状态
```

## 代码证据与取舍

- [派发入口](../../../internal/application/usecase/release_order.go#L2679)先预检，流程审批等待也可正常返回。[动作判定](../../../internal/application/usecase/release_order.go#L2924)区分整单与分段；完整发布不总是直通，带 [CD 前图门禁](../../../internal/application/usecase/release_order_approval_flow.go#L1120)时可先进入 building。[续跑](../../../internal/application/usecase/release_order_approval_flow.go#L613)按门禁和状态选动作。旧式[普通审批](../../../internal/application/usecase/release_order_approval.go#L124)只改审批结果，不等于图审批续跑。
- [定时处理](../../../internal/application/usecase/release_order_schedule.go#L606)：到期未批为 expired；build_deploy 分两次取到期阶段。触发流程审批时计划可为 blocked，不能拿计划 dispatched 当发布成功。[发布自动化](../../../internal/application/usecase/release_automation.go#L963)是另一入口：build_deploy 初次也只调用 Build。
- [跟踪成功分支](../../../internal/application/usecase/release_order_track.go#L450)尝试登记日志中的 URL，失败记警告。[Jenkins 参数组装](../../../internal/application/usecase/release_order.go#L3406)按作用域、模板和上游执行取值；[ArgoCD 镜像版本](../../../internal/application/usecase/release_order_argocd.go#L709)另有解析逻辑。两者均不以已核验的制品 ID + 摘要为统一前置条件。
- [应用级恢复](../../../internal/application/usecase/app_release_state.go#L317)预检后选择来源单；[标准回滚](../../../internal/application/usecase/release_order.go#L795)与[快照执行](../../../internal/application/usecase/release_order_argocd.go#L459)分开，已写入目标可能部分成功。现有[健康判断](../../../internal/application/usecase/release_order_track.go#L758)不等于逐目标核对内容。[参数重放](../../../internal/application/usecase/release_order.go#L924)在 CD 无参数、CI 有参数时可退回 CI，若有 CD 绑定还会[继续 CD](../../../internal/application/usecase/release_order.go#L2038)。
- **保留**审批、定时准入、失败阻断和可审计的恢复。**纠正**必需产出未核验仍能部署、可变版本冒充历史内容。**废弃**依赖动作名和订单状态猜测交付意图；v2 用显式输入与固定摘要支持独立 CD、晋级和业务回滚。无必需产出的 CI 仍合法。

## 复测与缺口

```sh
go test -mod=readonly -count=3 -run 'ReleaseFlowBaseline|BuildRequiresCD|FullReleaseContinues|DeployDispatchFromBuilt|ReleaseOrderScheduleDispatch|DispatchStartsCustomApproval|BeforeCDApproval|CreateStandardRollback|ArgoCDRollbackExecution|ReplayContinuesToCD|CreatePipelineReplayByOrderRetries|TrackReleaseExecutionRecordsArtifact|BuildSuccessWaitsForBuild|PrecheckExecuteBlocksIncomplete' ./internal/application/usecase
```

Windows amd64、Go 1.25.14，17 个顶层测试三轮通过（新增 2 个，含 9 个子场景）。已有样例还覆盖[构建后 Hook](../../../internal/application/usecase/release_order_segmented_test.go#L1231)、[CD 前审批](../../../internal/application/usecase/release_order_approval_flow_test.go#L321)、[定时过期](../../../internal/application/usecase/release_order_schedule_test.go#L209)。未验证真实厂商、MySQL、多进程竞争、前端入口对不同模板的可达性或自动化全链路。P0-03 核对重启与不确定提交，P0-04/05 深入适配边界，P0-06/08 核对参数和授权。
