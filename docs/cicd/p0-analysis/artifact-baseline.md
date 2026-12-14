# P0-01 · v1.3.7 制品链路基线

[任务 #15](https://github.com/opsre/gos/issues/15) · [P0 索引](tasks.md) · 生产代码基线 ef00d675

**结论：旧记录表示某个发布单里该 URL 最近一次登记的元数据，不是不可变的制品版本。** 旧 ID 可用于关联迁移来源，不足以证明某次部署实际消费的内容。以下是现状，不是 v2 应保留的全部行为。

## 写入路径（源码核对）

1. [v1 制品中心 API](https://github.com/opsre/gos/blob/32be6f94/frontend/src/api/artifact.ts) 调用 `POST /release-orders/:id/artifact-metadata`。[HTTP 处理器](../../../internal/interfaces/http/release_order_handler.go#L2662) 读取发布单，检查可见性和对应应用、环境的 `release.execute`，绑定请求后返回 200 与保存结果。它写元数据，不传输文件。
2. [Jenkins 跟踪器](../../../internal/application/usecase/release_order_track.go#L462) 在构建成功后直接调用用例。支持控制台读取时分段扫描 `GOS_ARTIFACT_URL`，按 URL 去重，扫描阈值为 8 MiB。逐条写入执行 ID、阶段、推断的文件名和类型、构建号及来源，不提供内容摘要。没有可读日志或没有匹配项时可无产出；登记失败记警告，仍继续推进。**构建成功不证明所有制品已登记。**
3. [RecordArtifactMetadata](../../../internal/application/usecase/release_order_artifact_metadata.go#L85) 校验发布单存在、URL 非空、大小非负、非空阶段合法，序列化扩展字段。执行 ID 和摘要可空；这里不校验执行归属、不下载或验算内容。生成的 `roart` ID 不一定是最终保存 ID。
4. [UpsertArtifactMetadata](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3733) 在事务内按发布单 ID 和 URL 查最近一条。未命中则插入；命中则保留 ID 与创建时间，重写执行 ID、阶段、摘要、版本等字段。执行 ID、摘要不参与匹配。MySQL 与 SQLite 建表代码中的 URL 索引非唯一，顺序重复写入的结果不能证明并发幂等。

## 查询、可见性与删除

| 入口 | v1 行为与边界 |
| --- | --- |
| [GET /release-orders/:id/artifact-metadata](../../../internal/interfaces/http/release_order_handler.go#L2538) | 检查发布单展示权限及单据可见性，按订单查询。MCP 的[单据制品读取](../../../internal/interfaces/http/mcp_read_tools.go#L323)也调用同一列表用例。 |
| [GET /artifacts/release-order-metadata](../../../internal/interfaces/http/release_order_handler.go#L2585) | 根据当前用户、应用与环境范围筛选。已有[可见性测试](../../../internal/infrastructure/persistence/sqlrepo/release_repository_visibility_test.go)覆盖环境权限和本人、审批相关例外。[汇总 SQL](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L3974)内联发布单，缺失的仓库信息可能由当前应用配置补全，并非原始快照。 |
| [DELETE /release-orders/:id/artifact-metadata/:artifact_id](../../../internal/interfaces/http/release_order_handler.go#L2705) | 检查可见性与执行权限。[用例](../../../internal/application/usecase/release_order_artifact_metadata.go#L174)核对发布单归属，有执行 ID 则拒绝单删；判断依据不是 source 标签。删除的是元数据，不是仓库文件。 |
| [DeleteOrders](../../../internal/infrastructure/persistence/sqlrepo/release_repository.go#L4556) | 删除发布单时一并清理其制品元数据，包含有执行 ID 的记录。已清理或已覆盖的历史不能靠当前表恢复。 |

## 四个复现样例（隔离 SQLite，顺序写入）

| 输入 | 实测结果 | 对 P1 的约束 |
| --- | --- | --- |
| 同单、同执行分别登记 app.jar 和 app.zip | 保留两条，更新其中一条不影响另一条 | 允许一个执行有多个具名产出，不取首条作为默认输入 |
| app.jar 同 URL 再报不同摘要 | ID 和创建时间不变，摘要和更新时间变为新值 | 不以 URL 或旧 ID 推断历史内容；不能把今天下载的内容回填为历史版本 |
| 提供校验字段但无执行 ID | 登记成功，执行 ID 为空 | 缺失不等于已证明是人工来源；保留证据，不伪造执行 |
| 有执行 ID 但无摘要 | 登记成功，摘要类型和值均为空 | 标为待核验，不直接晋级或回滚 |

测试中的摘要为占位字符串，仅验证存取语义，不代表内容或格式校验通过。新增断言见[用例测试](../../../internal/application/usecase/release_order_artifact_metadata_test.go)与[存储测试](../../../internal/infrastructure/persistence/sqlrepo/release_repository_test.go)。

## 复测与限制

在仓库根目录执行（Windows amd64、Go 1.25.14，SQLite 测试库、模拟 Jenkins）：

```sh
go test -mod=readonly -count=3 -run 'ArtifactMetadata|ArtifactURLFromJenkinsLog|ReleaseRepository.*Visibility' ./internal/application/usecase ./internal/infrastructure/persistence/sqlrepo ./internal/interfaces/http
```

本次 13 个顶层测试，三轮通过，含 HTTP、跟踪器、查询、可见性和清理。未验证真实 MySQL 并发、真实仓库保留策略、生产样本分布或外部 Jenkins；未触发真实发布。P0-02 核对哪些发布路径实际消费了制品；P0-07 区分原始字段与查询补全值，设计只读缺口统计。P1 另行评审身份、幂等键、来源保留和待核验策略。
