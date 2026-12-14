# P0-03 · 调度状态、恢复与并发

[任务 #17](https://github.com/opsre/gos/issues/17) · [发布场景](release-flow.md) · [P0](tasks.md) · 基线 ecd9e201

**当前调度分散在发布用例、跟踪器、定时器与存储层。** 认领成功说明有工作者准备派发，不证明厂商已接单。单进程防重复、数据库条件更新和外部提交是三个不同的边界。

## 入口清单（静态核对）

| 谁在推进 | 何时发生 | 对状态的影响 |
| --- | --- | --- |
| [派发](../../../internal/application/usecase/release_order.go#L2679)、[批次](../../../internal/application/usecase/release_order_concurrent.go#L78) | 手工、HTTP、MCP 等 | 预检、审批、锁、写单据状态和执行人；并非直接调用 Job |
| [审批续跑](../../../internal/application/usecase/release_order_approval_flow.go#L613)、[计划](../../../internal/application/usecase/release_order_schedule.go#L606)、[自动化](../../../internal/application/usecase/release_automation.go#L963) | 批准、计划到期、满足自动化规则 | 再选执行动作；计划的 dispatching 和发布执行的 running 不是同一状态 |
| [服务启动](../../../cmd/server/main.go#L431) → [通用定时循环](../../../internal/bootstrap/jenkins_scheduler.go#L49) | 启动先跑一次，之后按间隔轮询，非正值默认 10 秒 | [跟踪器](../../../internal/application/usecase/release_order_track.go#L62)分批取单（每页 100），逐单重读；单笔错误计入 FailedOrders，不等于订单终态 |
| [实时快照与订阅](../../../internal/interfaces/http/release_order_realtime_handler.go#L168) | 快照可触发同步，订阅[刷新](../../../internal/interfaces/http/release_order_realtime_handler.go#L309)默认间隔 2 秒 | [SyncOrder](../../../internal/application/usecase/release_order_track.go#L124)先查是否可跟踪；普通列表读取并非调度器 |
| [取消](../../../internal/application/usecase/release_order.go#L2407)、[手工步骤](../../../internal/application/usecase/release_order.go#L3921) | 人工操作 | 取消尝试中止外部执行，关闭本地单元和相关步骤；步骤完成也可反推订单状态 |

[后台候选 SQL](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L2247)包含 building、running、queued、deploying，以及有指定 Hook 状态的部分终态。实时路径对失败 Hook 另判阻塞性。后台列表筛选后[重读](../../../internal/application/usecase/release_order_track.go#L209)不重复实时过滤，不能把候选列表当成所有权证明。

## 三层状态与写入点

图为主要可达路径，非穷举。方框内的斜线表示备选，非顺序；订单与执行均有 running，但指代不同。

```mermaid
flowchart TD
    subgraph O[订单]
      P[pending] --> A[pending_approval / approving]
      A --> B[approved]
      A --> R[rejected]
      P --> D[deploying]
      B --> D
      P --> C[building]
      B --> C
      C --> W[built_waiting_deploy]
      W --> D
      D --> H[running / 收尾]
      C --> H
      H --> T[success / failed]
      D --> T
      D --> X[cancelled]
      W --> X
    end
    subgraph E[执行单元]
      EP[pending] -->|条件认领| ER[running]
      ER --> ET[success / failed / cancelled]
      EP --> ES[skipped / cancelled]
    end
    subgraph S[订单步骤]
      SP[pending] --> SR[running]
      SR --> ST[success / failed]
      SP --> ST
    end
    D -.跟踪派发.-> EP
    ER -.进度.-> SR
    ET -.汇总及 Hook.-> H
```

- **订单**：[动作和模式](../../../internal/application/usecase/release_order.go#L2924)决定 building 或 deploying；[Hook 与汇总](../../../internal/application/usecase/release_order_track.go#L847)决定暂停、继续或收尾。[状态枚举](../../../internal/domain/release/entity.go#L118)还包含 draft、queued、deploy_success、deploy_failed 等。等待资源不总会写 queued：可以处于派发状态且未开始。[更新 SQL](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L2380)按 ID 写入。
- **执行**：[创建](../../../internal/application/usecase/release_order.go#L4127)按绑定生成 pending。[认领](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3636)之后才提交，后续[更新](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3673)按订单与 scope 覆盖状态及引用。失败可[跳过后续单元](../../../internal/application/usecase/release_order_track.go#L970)。无独立尝试记录。
- **步骤**：[markStep](../../../internal/application/usecase/release_order.go#L3767)和 StartStep / FinishStep 通过[步骤存储](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L4204)按订单与步骤代码更新。不是每个步骤都有独立执行权。取消时步骤可为 failed，不能据此推断订单为 failed。

## 并发与故障窗口

1. [进程内按单互斥](../../../internal/application/usecase/release_order.go#L229)覆盖派发、跟踪、取消。外部查询未返回时取消会等待。不同进程不共享该锁。
2. [准入与取锁](../../../internal/application/usecase/release_order_precheck.go#L832)结合活跃订单、应用、应用环境或 GitOps 仓库分支的资源键，按策略排队或拒绝；同批次存在排队例外。[存储事务](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3357)清过期锁、查所有者、插入或复用；跟踪续期，暂停/收尾/取消释放。锁超时是租约，不是外部任务超时。锁键与状态是普通索引，未证明多个实例同时抢占时互斥或严格 FIFO。
3. 同一单同一 scope 只能有一行，pending 条件更新及受影响行数防重复认领。[提交及保存引用](../../../internal/application/usecase/release_order.go#L3245)不在同一事务。后续常规状态写没有尝试版本条件，不保证迟到结果不覆盖终态。没有证据表明跨进程恰好一次。
4. [无地址分支](../../../internal/application/usecase/release_order_track.go#L316)用订单更新时间判断两分钟宽限，并非通用执行截止时间。队列或构建查询返回未找到时另走步骤失败逻辑，不能等同为同一策略。

## 隔离复现

[新增测试](../../../internal/application/usecase/release_order_scheduler_baseline_test.go)：用内存 SQLite、可调时钟和记录提交次数的模拟 Jenkins。所谓重启指重新创建管理器、跟踪器，复用数据库和模拟外部系统，不代表真实进程硬退出。

| 单 CD 故障注入 | 观测结果 |
| --- | --- |
| 连续两次 Execute，首次提交后重建跟踪器 | 第二次请求被拒；有队列地址时后台扫描恢复到 success，额外扫描未重提 |
| 外部已接收，注入一次队列地址落库失败 | 认领已落库，running 但无地址；119 秒仍 deploying，120 秒 failed，121 秒仍失败，只有一次提交 |
| 发出提交后返回 DeadlineExceeded | 本地订单和执行均 failed，不能证明未受理 |
| 已拿到队列地址，取消请求超时 | 一次取消尝试，本地订单和执行均 cancelled，不能证明外部已停止 |

```sh
go test -mod=readonly -count=3 -run 'SchedulerBaseline|TrackerSerializesSameOrder|RealtimeSyncOrderDoesNotDispatch|CancelWaitsForTracker|CancelPendingOrder|CancelRunningOrder|SyncCancelledOrder|ConcurrentQueueOwner|ConcurrentBatchConflict|QueuedFullRelease|ClaimsPendingExecutionOnce|TrackerFinalizesJenkins|SyncFailedOrderCloses' ./internal/application/usecase
```

Windows amd64、Go 1.25.14，14 个顶层测试三轮通过。另含[互斥与取消](../../../internal/application/usecase/release_order_realtime_track_test.go)、[队列](../../../internal/application/usecase/release_order_concurrent_test.go)、[重复认领](../../../internal/application/usecase/release_order_segmented_test.go#L920)。未实测 MySQL 竞争、网络分区、真实 Jenkins、ArgoCD 或多进程故障。

**v2 A7 验收输入**：先持久化尝试身份与幂等键，再提交。重启先检查归属及外部引用，无证据时转待核实。取消请求与取消完成分开；迟到回调按尝试和状态版本校验。分别验证“未提交”“已受理未保存”“已保存未完成”和“完成后回调重复”。这是 P3/P4 目标，非现有保证。
