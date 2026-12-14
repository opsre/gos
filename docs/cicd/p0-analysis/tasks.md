# P0 · 架构分析与业务基线

[开发入口](../README.md) · [P0 里程碑](https://github.com/opsre/gos/milestone/1)

本阶段只分析、补测试与文档，不改生产行为或表结构。按[独立重构决策](../../decisions/002-v2-replacement.md)区分应保留的业务约束与可废弃的旧行为。先建立制品和发布基线，再核对调度、适配器及公共能力。依赖指交付物可用，不等于已批准进入下一阶段。

| Issue | 任务 | 前置 | 交付物 |
| --- | --- | --- | --- |
| [P0-01 · #15](https://github.com/opsre/gos/issues/15) | 现有制品体系分析 | 无 | [制品链路基线与 Go 回归测试](artifact-baseline.md) |
| [P0-02 · #16](https://github.com/opsre/gos/issues/16) | 发布流程分析 | P0-01 | [发布场景矩阵与时序图](release-flow.md) |
| [P0-03 · #17](https://github.com/opsre/gos/issues/17) | 调度引擎分析 | P0-02 | [调度状态图、入口与并发控制清单](scheduling.md) |
| [P0-04 · #18](https://github.com/opsre/gos/issues/18) | Jenkins 耦合分析 | P0-02 | [Jenkins 依赖矩阵及模拟调用清单](jenkins.md) |
| [P0-05 · #19](https://github.com/opsre/gos/issues/19) | ArgoCD 与 GitOps 耦合分析 | P0-02 | [部署时序图和 GitOps/ArgoCD 边界清单](argocd-gitops.md) |
| [P0-06 · #20](https://github.com/opsre/gos/issues/20) | 参数体系分析 | P0-01、P0-02 | [参数来源、优先级与 v2 归属表](parameters.md) |
| [P0-07 · #21](https://github.com/opsre/gos/issues/21) | 数据库分析 | P0-01、P0-03 | [ER 图、历史数据风险与只读盘点清单](database.md) |
| [P0-08 · #22](https://github.com/opsre/gos/issues/22) | 公共能力分析 | P0-02、P0-03 | [公共能力矩阵与门禁清单](gates.md) |
| [P0-09 · #23](https://github.com/opsre/gos/issues/23) | 回归测试基线 | P0-01 至 P0-08 | [业务场景测试集与保留、纠正、废弃清单](regression.md) |
| [P0-10 · #24](https://github.com/opsre/gos/issues/24) | 最终重构方案评审 | P0-09 | [总体技术设计、替换与恢复方案及评审记录](design.md) |

阶段出口：能从发布请求追踪到每次外部调用、制品读写及终态；覆盖现状架构图、发布时序、数据库关系与耦合清单。按测试、静态证据、未验证三类标注结论，提交保留、重构、新增、废弃及数据保护与单引擎切换计划。负责人确认后再启动 P1。
