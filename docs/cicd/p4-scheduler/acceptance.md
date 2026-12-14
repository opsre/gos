# P4 · 通用调度内核与隔离验收

2026-12-15 · [里程碑](https://github.com/opsre/gos/milestone/5) · [任务与依赖](../backlog.md) · [故障窗口](../p0-analysis/scheduling.md)

本次是开发分支上的内核和内部用例，**尚未替换应用的旧发布入口**。不启动第二个派发器，不改 v1 的库、模板或在途单。通用 HTTP 和自定义脚本仍暂缓，无需等这两项才能继续。

## 运行约束

- [编译](../../../internal/application/workflow/template.go)只接收 v2 强类型节点和依赖，从授权目录解析实现与实例。流程快照只存凭据引用，不能对外返回存储字节。配置和运行记录均不得写入密钥、令牌或原始敏感日志。版本摘要用于一致性核对，不替代存储访问控制。
- [依赖解析](../../../internal/domain/workflow/graph.go)区分顺序、标量和制品。跳过的节点能满足顺序要求，不能虚构必填值。原生步骤只读，不是调度单元。CI 的具名输出通过尝试绑定；CD 复验制品身份、内容与实时资格，再按实际输入校验审批。
- [持久化](../../../internal/infrastructure/persistence/sqlrepo/workflow_run.go)以应用、运行和版本作条件更新。发布版本、运行和资源占用独立存储。节点、尝试、后继和待通知事件同事务写入。按应用、环境和资源拒绝并发冲突，不保证 FIFO。当前每版至多 256 个节点，版本和运行记录上限分别为 8、12 MiB；容量和归档需在切换前评估。
- [派发](../../../internal/application/workflow/dispatch.go)先准入、持久认领，再复核提交。尝试 ID 同时作为外部请求键。提交确认丢失不能当作失败；[接管](../../../internal/application/workflow/recovery.go)只能核对。无法查证时保留占用和处理证据，不提供直接改成功的入口。暂停或取消不伪造外部终态。

## A7 隔离演练

| 窗口 | 观察结果 |
| --- | --- |
| 认领后、外部调用前中断 | 无引用，转待核实；外部提交 0 次，旧归属写入无效 |
| 响应丢失，或已受理但写引用失败 | 分别模拟；各提交 1 次，接管不重发 |
| 双工作者竞争，已存引用未完成 | 1 次提交，接管按原引用查询 1 次，确认后才推进 |
| 完成回调同时重复到达、随后再回放或迟到 | 状态版本只增加 1，终态事件 1 条，迟到运行中事件不回退 |
| CI 成功但登记滞后，随后文件被替换 | 两次拦截；补齐凭证、恢复原内容后，合计构建 1 次、部署 1 次 |

[模拟提交和接管](../../../internal/application/workflow/fault_test.go) · [回调竞争](../../../internal/application/workflow/callback_test.go) · [制品串联](../../../internal/application/workflow/chain_test.go) · [双库重开](../../../internal/infrastructure/persistence/sqlrepo/workflow_run_test.go)

## 验证

Windows amd64、Go 1.25.14、临时 SQLite 与独立本机 MySQL 8.4.5。双库测试沿用隔离库助手；未指定专用回环测试 DSN 时 MySQL 用例跳过，本次已启用。

```sh
go test -mod=readonly -count=3 ./internal/domain/workflow ./internal/application/workflow ./internal/infrastructure/persistence/sqlrepo
go test -mod=readonly -count=1 ./...
go vet -mod=readonly ./...
```

相关包三轮通过，全量 26 个包通过、25 个无测试文件，vet 通过。根目录 `node --test "tests/*.test.mjs"` 18/18 通过。重启通过重开连接、替换工作者和注入写入失败模拟；未执行操作系统强杀、真实构建、部署、外部通知、网络分区或生产切换。不承诺跨系统恰好一次。

## 阶段出口仍待验证

- [#98](https://github.com/opsre/gos/issues/98)：接通真实的 v2 订单审批状态和权限实现，替换旧审批续跑及自动化派发路径；目前仅验证内部准入端口。
- [#100](https://github.com/opsre/gos/issues/100)：接入持久化到期扫描和唯一后台派发入口；目前仅验证已加载运行的到期准入。
- [#102](https://github.com/opsre/gos/issues/102)：将发布单创建、在途状态和终态回写接到 v2 运行，验证真实订单存储的双向关联；目前仅验证授权追踪和模拟订单。
- [#103](https://github.com/opsre/gos/issues/103)：待 #98、#100、#102 完成后，用实际应用入口复跑 A7，核对旧刷新与跟踪路径不再派发。

上述工作还需落实可信回调认证、制品结果和人工证据来源、通知消费者、超时扫描与受支持的外部取消调用，核查未提交的审批或暂停竞争。按[替换顺序](../p0-analysis/design.md)验证保留场景后再删除旧路径。不得把内部用例视为线上功能或开启双派发。
