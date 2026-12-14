# P0-05 · GitOps 与 ArgoCD 的部署边界

[任务 #19](https://github.com/opsre/gos/issues/19) · [P0](tasks.md) · 基线 2ccab2c7

```mermaid
sequenceDiagram
    participant G as GOS 发布用例
    participant R as GitOps 仓库
    participant A as ArgoCD
    G->>A: 按环境和绑定解析应用
    G->>R: 更新 Values 或清单及镜像
    opt 文件有变化
        R->>R: commit 并 push
        Note over R,A: 开启自动同步时，推送可能已触发部署
    end
    R-->>G: 文件、变更标记、提交 SHA
    G->>G: 记录步骤及适用的 Helm 快照
    G->>A: SyncApplicationWithRevision，传分支
    A-->>G: 请求返回
    loop 跟踪器轮询
        G->>A: 查询应用
        A-->>G: sync、health、operation phase
    end
```

## 调用和失败边界（静态证据）

| 操作 | 前置与副作用 | 失败后核对 |
| --- | --- | --- |
| [上下文](../../../internal/application/usecase/release_order_argocd.go#L1007) | 按环境解析实例，按绑定查应用；[名称不存在](../../../internal/application/usecase/release_order_argocd.go#L1094)时按路径匹配，同路径多条拒绝 | 确认实例、应用、源路径、环境；不靠第一个匹配目标部署 |
| [输入](../../../internal/application/usecase/release_order_argocd.go#L709) | 版本来自 CI/CD 参数、Jenkins 构建号或订单标签；[分支映射](../../../internal/application/usecase/release_order_argocd.go#L1223)优先于应用键与环境拼接 | 分支、镜像标签均会漂移；需固定目标配置版本与制品摘要 |
| [写配置](../../../internal/application/usecase/release_order_argocd.go#L225) | Helm 调用 ApplyValuesRules 并存快照；另一分支可先 ApplyManifestRules 再 UpdateKustomizationImage。每个[内部操作](../../../internal/infrastructure/gitops/service.go#L662)可自行提交推送，步骤不是独立事务 | 后续失败不撤销先前 push。核对远端内容、SHA 与变更文件；[非快进重试](../../../internal/infrastructure/gitops/service.go#L1033)可能 rebase |
| [同步](../../../internal/application/usecase/release_order_argocd.go#L372) | 即使配置无变化也可能发起 Sync；[客户端](../../../internal/infrastructure/argocd/client.go#L207)请求 revision 是传入的分支，并非强制固定提交 | 超时不能认定未受理；查当前 operation、目标及实际 revision、是否已自动同步 |
| [跟踪](../../../internal/application/usecase/release_order_track.go#L687) | 本地同步步骤未成功不判健康。之后读取应用级信号，未逐一校验所有目标的已部署 SHA | 本次操作和历史健康可能冲突。缺证据时 v2 应待核实，不能提前宣告生效 |
| [回滚](../../../internal/application/usecase/release_order_argocd.go#L459) | 遍历来源 Helm 快照，按当前映射选分支，应用规则并保存新快照，再逐目标同步 | 中途失败已有部分副作用。逐目标核对，不能整批盲重放。不是数据库回退或精确 Git revert |

## 健康判定实验

[模拟测试](../../../internal/application/usecase/release_order_argocd_baseline_test.go)从已运行的 CD 开始，单轮观察执行状态，所有查询均未重新发起同步。

| 本地 Sync 步骤 | sync / health / phase | v1 执行状态 |
| --- | --- | --- |
| pending | Synced / Healthy / Succeeded | running |
| success | Synced / Healthy / Running | running |
| success | Synced / Healthy / Succeeded | success |
| success | OutOfSync / Degraded / Failed | failed |
| success | Synced / Healthy / Failed | **success（冲突被成功分支抢先匹配）** |
| success | 空 / Healthy / 空 | **success（信号缺失）** |

[判断顺序](../../../internal/application/usecase/release_order_track.go#L758)解释了最后两例。P3-11/12 需将 Git 写入、同步、健康分开建模。审批必须在首个可能影响环境的动作之前；若要求 push 后审批，先证明变更分支未被自动消费，无法证明就拒绝该计划。上述是设计要求，不推断任何实际集群配置。

```sh
go test -mod=readonly -count=3 -run 'ArgoHealthBaseline|ArgoCDRollback|ArgoCDSourcePath|ResolveGitOpsTargetBranch|BuildGitOpsCommit|CreateStandardRollback|PipelineStageLogReturnsArgo|BuildCommitMessage|NormalizeHoisted' ./internal/infrastructure/gitops ./internal/application/usecase
```

Windows amd64、Go 1.25.14，15 个顶层测试三轮通过。含[双快照模拟](../../../internal/application/usecase/release_order_argocd_rollback_test.go#L170)、提交消息、路径与分支。未连接远端 Git、真实 ArgoCD 或集群，未实测自动同步、部分失败恢复与多目标最终健康。
