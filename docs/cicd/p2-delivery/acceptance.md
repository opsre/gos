# P2 · 制品驱动发布验收

2026-12-15 · [里程碑](https://github.com/opsre/gos/milestone/3) · [任务 #41–#53](../backlog.md) · [已批准设计](../p0-analysis/design.md) · [P1 契约](../p1-artifacts/contract.md)

结论：在隔离环境通过 [A1–A6](../roadmap.md)，可进入 P3 能力与执行器契约评审。仅交付内部用例、存储和模拟验证，不代表可从当前页面或 API 发起 v2 部署。代码从 92627574 开始，功能截止 95d19f35，验收提交另含贯穿用例。

## 可回放的业务行为

[一次构建，三次部署](../../../internal/application/delivery/acceptance_test.go)：同次 CI 登记 JAR、镜像，反序回调不增加来源。测试环境只选 JAR；预生产只选镜像；生产复用预生产已批准并成功部署的镜像。构建 1 次，模拟部署 3 次，三次独立冻结和审批。复核时只读固定内容，不使用工作区、旧发布管理器或旧调度任务。

| 验收 | 回放与检查点 |
| --- | --- |
| [A1](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry_acceptance_test.go) | 两个具名结果、一份回执；相同内容的外部导入不继承 CI 信任。 |
| [A2](../../../internal/application/delivery/deploy_only_test.go) | 仅构建时部署 0 次；仅部署不创建构建尝试；撤权、结果不明重放均不增加提交。 |
| [A3](../../../internal/application/delivery/promotion_test.go) | 同标签被新内容复用，生产仍指向原来源、位置、摘要。取不到内容时阻断，重新可用后只提交原内容。 |
| [A4](../../../internal/application/delivery/rollback_test.go) | 回滚限同应用、同环境、同目标成功记录，显式选择当前配置，新建单据和部署；不修改原记录、不恢复数据库或外部状态。 |
| [A5](../../../internal/application/delivery/batch_test.go) | 已核验的外部文件投向镜像能力，构建和部署均为 0 次。独立核验通过的[外部镜像](../../../internal/application/delivery/source_test.go)能单独部署。 |
| [A6](../../../internal/application/delivery/acceptance_test.go) | 必需项缺失、某项停用时整批拒绝；相同内容更换来源也不能沿用旧批准。配置、能力、实现、权限或审批版本变化后，原单失效，须新单重批。 |

## 调用和存储边界

- [建单](../../../internal/application/delivery/order.go)：应用 + 创建人 + 请求键幂等；规范化排序后比较请求。相同键不同请求报冲突。应用、环境、目标、身份及操作均由平台授权端口检查。P2 每单一个明确目标、一个独立审批人；执行者限创建者。单项 0..1 或 1 个，共 1..100 个具名输入，至少一个必需项。配置只存不可变版本引用。
- [状态推进](../../../internal/application/delivery/run.go)：完整发布走 Create → Build → Prepare → Approve → Execute。仅构建止于构建结果，纯检查允许无产出；结果迟到可用 FinishBuild 复核。仅部署直接 Prepare；晋级和回滚只接受历史单号，服务端取原选品。每一步由测试显式驱动，无轮询器、派发器或客户端决策。提交结果不明不重发。
- [准入](../../../internal/application/delivery/gate.go)：构建成功与制品可信是两个条件。CI 必须有对应成功尝试、修订及具名声明；外部导入不伪造 CI。读取 P1 已授权来源、检查独立核验证据、停用和仓库绑定，重读原始字节。审批前、执行前均检查；多制品读取后再复核资格。不能用一个标签或同摘要的另一条来源替代。执行器仍须严格按快照取用并校验，不能假设批准后对象不会失效。
- [详情](../../../internal/application/delivery/detail.go)和[环境查询](../../../internal/application/delivery/environment.go)为只读用例，分别返回请求、来源、实选快照、回滚限制及按目标的期望和最近成功版本。不修改现有 HTTP、MCP 和前端。
- [独立存储](../../../internal/infrastructure/persistence/sqlrepo/delivery_store.go)：先初始化 P1 表，再初始化 delivery_order、delivery_build_output、delivery_input、delivery_target、delivery_history。JSON 持久化请求、快照和审批人；版本条件更新、输入唯一键、目标递增序号与提交意图同事务。部署按提交序号排序；上一笔未决时不能覆盖目标。失败不冒充成功。断开重连后保留结果，不删除历史、不双写旧表。

## 验证记录

Windows amd64、Go 1.25.14、Node 22.22.2。按 [P1 隔离配置](../p1-artifacts/storage.md)运行临时 MySQL 8.4.5。应用用例走内存 SQLite、真实制品登记与核验用例，构建、授权、仓库、证明和部署使用模拟依赖。双库覆盖 A1 和[独立存储](../../../internal/infrastructure/persistence/sqlrepo/delivery_store_test.go)，不是所有业务场景都跑了 MySQL。

```sh
go test -mod=readonly -shuffle=on -count=5 ./internal/application/delivery ./internal/domain/delivery
go test -mod=readonly -count=3 -v -run 'TestDeliveryStore|TestArtifactAcceptanceA1' ./internal/infrastructure/persistence/sqlrepo
go test -mod=readonly -count=1 ./...
go vet -mod=readonly ./...
node --test "tests/*.test.mjs"
```

业务测试随机顺序五轮通过。双库各三轮通过，覆盖重开、8 路认领、整批回滚、迟到写回、失败后最近成功不变。全仓 19 个 Go 包通过，24 个包无测试文件；vet 通过。根目录 Node 18/18 通过。无前端改动，未复跑前端套件；[存量问题](../p1-artifacts/acceptance.md)仍保留。

未接入真实凭据、仓库、证明、CI/CD、通知与生产授权策略。P3 验证受控工具适配；P4 负责唯一派发、超时、取消、核对、审批工作流和 A7。P2 的 building、submitting、unknown 不自动恢复或重投；没有人工解锁入口。P5 统一页面、API、MCP 和身份审计。未触发真实发布，未迁移或清理业务数据。回退本阶段仅停用独立调用端，保留对应版本存储和待核对记录。
