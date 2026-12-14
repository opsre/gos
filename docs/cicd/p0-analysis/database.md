# P0-07 · v1 发布数据与历史证据

[任务](tasks.md) · [#21](https://github.com/opsre/gos/issues/21) · [制品样例](artifact-baseline.md) · [独立重构决策](../../decisions/002-v2-replacement.md)

## 逻辑 ER（静态）

线表示业务关联，不代表数据库外键或级联保证。可空端也包含空字符串、旧数据缺列和目标已被清理的情况。

```mermaid
erDiagram
    applications ||--o{ pipeline_bindings : application_id
    pipelines ||--o{ pipeline_bindings : pipeline_id
    pipeline_bindings |o--o{ release_template_binding : binding_id
    release_template ||--o{ release_template_binding : template_id
    release_template |o--o{ release_order : template_id
    applications ||--o{ release_order : application_id
    release_order ||--o{ release_order_execution : release_order_id
    release_order ||--o{ release_order_param : release_order_id
    release_order ||--o{ release_order_step : release_order_id
    release_order ||--o{ release_order_pipeline_stage : release_order_id
    release_order ||--o{ release_order_artifact_metadata : release_order_id
    release_order_execution |o--o{ release_order_artifact_metadata : execution_id
    artifact_repository_config |o--o{ release_order_artifact_metadata : repository_id
    release_order ||--o{ release_order_deploy_snapshot : release_order_id
    release_order ||--o| app_release_state : release_order_id
    release_order ||--o{ release_execution_lock : release_order_id
    release_order ||--o{ release_order_approval_record : release_order_id
    release_order ||--o| release_order_approval_flow_instance : release_order_id
    release_order_approval_flow_instance ||--o{ release_order_approval_flow_task : instance_id
    release_order_approval_flow_task ||--o{ release_order_approval_flow_task_record : task_id
    release_order ||--o{ release_order_schedule : release_order_id
    release_order_schedule ||--o{ release_order_schedule_approval_record : schedule_id
```

### 约束与风险

- [绑定](../../../internal/infrastructure/persistence/sqlrepo/pipeline_repository.go#L46)连接应用与流水线；[模板](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L270)按绑定与名称唯一，子绑定按模板与 scope 唯一，另有参数、GitOps 规则和 Hook。重新读取当前配置不能还原历史值。
- [MySQL](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L93) / [SQLite](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L383)：单号唯一；单内执行按 scope 唯一，步骤按 step_code 唯一，阶段按执行器类型、scope 和 stage_key 唯一，部署快照按实例和 Argo 应用唯一。这些键不适合作为任意多节点、多次尝试的身份。
- 制品元数据按单号 ID 与更新时间、执行 ID、单号 ID 与 URL 建普通索引。URL 索引 MySQL 只取前 255 字符，SQLite 使用全值。[更新查询](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3733)比较完整 URL，并非只比前缀；没有唯一约束保证并发去重。MySQL 字符集与排序规则应按副本实查，不能从 SQLite 推断大小写相等性。MySQL BIGINT 与 SQLite INTEGER 中的时间按存取代码核对单位。
- [环境状态](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L913)每单唯一，按应用、环境、当前标记查询并保留 previous_state_id；执行锁的 lock_key + status 是普通索引。另核对[审批流定义、应用绑定、实例快照和任务记录](../../../internal/infrastructure/persistence/sqlrepo/release_approval_flow_repository.go#L17)、[定时单与独立审批](../../../internal/infrastructure/persistence/sqlrepo/release_schedule_repository.go#L31)；到期索引与应用环境 CD 冲突索引不能代替幂等键。
- [单删](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3891)只删元数据；[整单清理](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L4556)在事务中删阶段、步骤、参数、执行、制品、普通审批记录、快照、锁及单本身。不能由此推断其他表、文件或外部构建也被删除；定时、流程审批及环境状态需单独核对。[仓库配置](../../../internal/infrastructure/persistence/sqlrepo/artifact_repository_config.go#L31)与元数据分开，[汇总查询](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3974)会使用应用当前配置补值，不作为历史证据。

## 只读核对（仅限另行授权的隔离副本）

1. 记录版本、快照时间和范围；禁止启动会自动初始化或升级表的服务。只读连接核对实际表、列与索引（SQLite 的 table_info / index_list，MySQL 的 information_schema）；缺列记为未知，不补表。
2. 按单据、执行、审批、定时状态分组计数，单独列出非终态、活动锁及仍有外部任务的数量。逐层按图做左连接缺失统计；各一对多关系分开统计，避免行数相乘。按应用环境核查当前状态是否多条、前序是否断链。
3. 在字段齐全的副本执行[只读汇总](../../../internal/infrastructure/persistence/sqlrepo/testdata/p0_artifact_inventory.sql)。分母是原始元数据行，不经过权限或仓库补值视图。只输出总数、缺单、空执行、执行不存在或串单、摘要字段不全、空仓库 ID。各列可重叠，空格判断用 SQL TRIM，不校验摘要格式、内容、来源真实性或对象存在性。
4. 只报告脱敏统计，另核对备份恢复能力；不导出凭据、URL、原始参数或审批正文。可归档：关联与时间完整的原始证据，保留其版本和权限；待核验：孤儿、关联冲突、可变标签、缺摘要或仓库、外部结果未知；仅凭现表不可恢复：已删行、URL 覆盖前的摘要或已丢失且无副本的字节。归档不等于可部署，不自动回填或导入 v2。

## 隔离验证

```sh
go test -mod=readonly -count=3 -run 'ArtifactInventoryBaseline|ReleaseRepository|CreateDeploySnapshot|ConfirmAppReleaseState|ReleaseScheduleRepository' ./internal/infrastructure/persistence/sqlrepo
```

Windows amd64 / Go 1.25.14，16 个顶层测试三轮通过。[盘点样例](../../../internal/infrastructure/persistence/sqlrepo/release_inventory_baseline_test.go)单连接开启 SQLite query_only 后执行：空表六项全零；混合样例依次为 4、1、1、2、3、2。首次单跑发现仓库补值测试依赖其他测试初始化加密密钥，已移除该查询样例无关的模拟凭据，保留补值断言。未读取实际业务库，未实测 MySQL、并发更新或外部对象。
