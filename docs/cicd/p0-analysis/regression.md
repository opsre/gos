# P0-09 · 可复跑的业务基线

[任务](tasks.md) · [#23](https://github.com/opsre/gos/issues/23) · [v2 验收场景](../roadmap.md)

## 复测

2026-12-14，提交 649eecdf，Windows amd64、Go 1.25.14、Node 22.22.2。仓库根目录执行；使用包内测试夹具、内存 SQLite、模拟时钟及本地模拟服务，不需要实际发布环境或外部凭据。

```sh
go test -mod=readonly -count=3 -v ./internal/application/usecase ./internal/infrastructure/persistence/sqlrepo ./internal/interfaces/http ./internal/infrastructure/jenkins ./internal/infrastructure/gitops
go test -mod=readonly -count=3 -shuffle=on ./internal/application/usecase ./internal/infrastructure/persistence/sqlrepo ./internal/interfaces/http ./internal/infrastructure/jenkins ./internal/infrastructure/gitops
go test -mod=readonly -count=1 ./...
node --test --test-reporter=tap "tests/*.test.mjs"
```

- 第一条按包统计顶层 PASS，每轮依次为 285、85、51、9、5，共 435 项，三轮 1305 次通过，未计子测试；含同包其他场景，不是 435 项新增测试。第二条随机顺序三轮通过。各专题链接另有小范围命令，存在重叠，不累加。
- 全仓 Go 有测试的 16 包通过、24 包无测试文件。根目录 Node 18/18 通过（仓库检查，不是前端测试）。不更改前端运行代码；[存量前端问题](../../development/testing.md)本轮未复测。

## 现状架构（静态；箭头表示调用或数据流）

```mermaid
flowchart LR
    UI[人工和 API] --> H[HTTP 会话与授权]
    M[MCP 工具] --> U[发布用例]
    H --> U
    T[定时和自动化] --> U
    A[审批续跑] --> U
    U <--> DB[(单据 / 步骤 / 执行 / 锁)]
    B[后台轮询 / 实时刷新] --> R[跟踪器]
    R <--> DB
    R --> J[Jenkins 队列与构建]
    J --> L[控制台 URL 提取]
    L --> D[(单据制品元数据)]
    H --> D
    R --> G[GitOps 写入 / ArgoCD 同步和健康]
    R --> N[阶段 Hook 与通知]
```

HTTP 对元数据的访问经用例和仓储，图中省略中间层。没有画出“制品元数据 → 所有 CD”的箭头：旧路径可仅凭上下文进入 CD。详见[发布时序与次数](release-flow.md)、[状态与认领](scheduling.md)、[数据库关系](database.md)。

## 证据与替换清单

| 隔离实验或静态依据 | 保留的场景 | 纠正或废弃的行为 → 新断言 |
| --- | --- | --- |
| [P0-01](artifact-baseline.md)：同单两文件、同 URL 覆盖；[P0-07](database.md)：缺执行、串单与补值 | 具名多产出、独立来源、应用可见性 | 废弃以单据 + URL 为身份及随单删除。P1 / A1：镜像和 JAR 两个结果；重放不增加关系，内容冲突拒绝，发布历史清理不破坏追溯 |
| [P0-02](release-flow.md)：模拟 CI/CD 提交次数及审批、回滚 | 完整、仅构建、仅部署、晋级、回滚；失败不得推进 | 废弃使用旧参数重跑充当回滚。P2 / A2–A5：选品后构建零次、晋级不换摘要、回滚新建记录、外部文件投错类型零调用 |
| [P0-03](scheduling.md)：丢失队列地址和超时；[P0-04](jenkins.md)：已受理无地址再次 POST | 任务可跟踪，内部阶段可观测，队列可取消 | 纠正“超时等于失败或已取消”。P3–P4 / A7：提交不明时核对，不重发；重启和重复回调不重复推进 |
| [P0-05](argocd-gitops.md)：冲突信号误判成功；[P0-06](parameters.md)：镜像字段优先级不一致 | 部署进度、配置来源、历史快照 | 废弃标签兜底、按工具临时取值。P2–P3 / A3、A6：批准与执行摘要一致；同步、健康、操作及目标版本一致才成功 |
| [P0-08](gates.md)：非审批人、已拒绝、已撤销、未批到期均不可继续 | 授权、审批、审计、到期调度和失败通知 | 纠正只在建单时查权限。P2、P4–P5 / A6、A7：撤权或改输入阻断；重复审批、回调和通知不重复产生副作用 |

## 替换规则与未覆盖项

保留业务场景，不保留错误期望。每次替换先在新契约写正反例，断言持久化事实和外部调用次数，再移除对应 v1 专属测试及实现；在任务中记录旧样例、新断言及提交。历史证据可在 [649eecdf](https://github.com/opsre/gos/tree/649eecdf/docs/cicd/p0-analysis) 查阅。

现有通过结果不能视为 A1–A7 已验收。未验证多实例争用、真实进程崩溃、MySQL、远端制品完整性与保留、真实 Jenkins / GitOps / ArgoCD、通知送达、浏览器端到端和版本切换。分别在 P1 双库与并发、P2 消费契约、P3 适配、P4 故障注入、P5 隔离演练中补齐；实际外部操作另行授权。
