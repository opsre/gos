# GOS v2.0.0 开发入口

以 v1.3.7 为基线。开发与评审目标分支均为 `codex/gos-v2`，不向 `main` 直接提交。本文是开发计划，不是已发布功能清单。

- [架构决策](architecture.md)：CI 生产制品、CD 消费制品，平台负责调度，执行器负责工具对接。
- [路线图与 A1–A7 验收](roadmap.md)：阶段出口、切换和恢复约束。
- [P0 任务与依赖](p0-analysis/tasks.md) · [P1–P5 任务规划](backlog.md) · [P1 制品契约](p1-artifacts/contract.md) · [P1 验收](p1-artifacts/acceptance.md) · [P2 验收](p2-delivery/acceptance.md) · [P3 验收](p3-capabilities/acceptance.md) · [P4 隔离验收](p4-scheduler/acceptance.md) · [任务模板](task-template.md)
- [GitHub 里程碑](https://github.com/opsre/gos/milestones)：以对应 Issue 的开关状态、验收项和评论为准；文档记录范围、决策与证据，不另维护进度百分比。

## 开发节奏

1. 阶段启动：复核前一阶段验收与遗留风险，再按任务模板建立本阶段 Issues，绑定里程碑。未开始阶段的条目是建议范围，不是排期承诺。编号不复用，调整范围保留映射。
2. 设计：按[独立重构决策](../decisions/002-v2-replacement.md)提取业务约束，记录接口替换、数据和恢复影响。P0-10 评审总体方案；已确认范围内可删除旧实现，新增重大取舍单独确认。新决策另建文档，从架构页链接。
3. 开发：从开发分支工作，独立任务单独提交，例如 `test(P0-01): 固定同地址重复上报行为 (Refs #15)`。子分支的 PR 目标必须是 `codex/gos-v2`。禁止把外部凭据、生产数据或个人 IDE 配置带入提交。
4. 验收：用隔离数据、模拟依赖验证正常、失败、重复与权限边界。Issue 中记录提交、命令、环境、结果、未覆盖项和后续任务。文档或测试变更也要核查差异。验收满足后显式关闭 Issue，不依赖合入默认分支自动关闭。
5. 阶段归档：汇总交付物、验收证据和未解问题，确认阶段出口后再关闭里程碑、细化下一阶段。发布与上线单独确认，不因任务清零自动执行。

## 版本里程碑

| 阶段 | 任务数 | 验收重点 |
| --- | ---: | --- |
| [P0](https://github.com/opsre/gos/milestone/1) | 10 | 架构与业务基线：提取发布场景、门禁和外部副作用，明确保留、重写与废弃边界。 |
| [P1](https://github.com/opsre/gos/milestone/2) | 13 | 独立制品中心：按 v2 契约建立镜像、文件、具名多产出、外部登记和来源追溯。 |
| [P2](https://github.com/opsre/gos/milestone/3) | 13 | 制品驱动发布：通过最小执行端口验证独立构建、选品部署、跨环境晋级与回滚（A1–A6）。 |
| [P3](https://github.com/opsre/gos/milestone/4) | 20（另 2 项暂缓） | 能力中心与执行器：统一能力契约，接入原生 Jenkins Pipeline、GitOps + ArgoCD 及 GOS Agent。 |
| [P4](https://github.com/opsre/gos/milestone/5) | 28 | 通用调度引擎：编排依赖、持久化状态、故障恢复与防重复执行（A7）。 |
| [P5](https://github.com/opsre/gos/milestone/6) | 15 | 平台整合与发布：完成 v2 入口、全量验收、单引擎切换和恢复演练，确认后再发布 v2.0.0。 |

原计划 101 项，当前交付范围 99 项；HTTP 请求与自定义脚本保留原编号，按需再启动。首个业务里程碑是 P2：同一次构建登记多个制品，独立选品部署、晋级和回滚，无须重跑构建。
