# P0-04 · Jenkins 依赖与可控边界

[任务 #18](https://github.com/opsre/gos/issues/18) · [P0](tasks.md) · [调度故障窗口](scheduling.md) · 基线 ab19140f

一次 GOS 提交、一次 HTTP POST、一个队列项、一次实际构建不是一一对应关系。完整 Job 可作为一个节点，原生 Stage 是进度和日志来源，不能据此声明独立重试、跳过、取消或恢复。

| 位置及调用方 | 输入 → 返回 | 异常与 v2 归属 |
| --- | --- | --- |
| [服务组装](../../../cmd/server/main.go#L160) → [Client](../../../internal/infrastructure/jenkins/client.go#L40) | 站点、用户名、令牌、超时 → 共享客户端 | [启动检查](../../../cmd/server/main.go#L59)失败可阻止启动；v2 按执行器实例解析凭据引用，禁止写入节点快照 |
| [目录同步](../../../internal/application/usecase/pipeline_sync.go#L57)、[查询](../../../internal/application/usecase/pipeline_query.go#L104)、[管理](../../../internal/application/usecase/jenkins_pipeline_manage.go#L62) | Job 全名、XML、脚本 → 目录、定义或创建/修改/删除结果 | 查询与编辑权限分离；原生配置管理不是调度器职责 |
| [参数同步](../../../internal/application/usecase/executor_param_sync.go#L44)、[执行预检](../../../internal/application/usecase/release_order_precheck.go#L371)、[提交前校验](../../../internal/application/usecase/release_order.go#L3312) | 本地快照 + 实时 Job 参数 → 候选与校验 | 支持读取时比对，预检读取失败可形成阻断；提交阶段读取失败与候选值不匹配是不同分支。适配器负责发现，业务层决定准入 |
| [参数组装](../../../internal/application/usecase/release_order.go#L3406)、[上游解析](../../../internal/application/usecase/jenkins_upstream_params.go#L64) | 发布参数、模板、CI BuildURL → 原生表单 | Job 名、构建号不是制品 ID；工具字段留在适配器 |
| [执行认领后](../../../internal/application/usecase/release_order.go#L3245) → [TriggerBuild](../../../internal/infrastructure/jenkins/client.go#L214) | Job、参数 → Location | 无参数有两个候选端点，403 可另取 crumb 再试。无 Location 不是未受理证明；提交超时本地会记失败 |
| [跟踪器](../../../internal/application/usecase/release_order_track.go#L340) → [队列与构建](../../../internal/infrastructure/jenkins/client.go#L292) | 队列地址 → 等待、取消原因或 BuildURL；构建地址 → building、result | SUCCESS 继续；FAILURE、UNSTABLE、NOT_BUILT 阻断；ABORTED 执行取消。空结果继续等待。查询错误不等于构建失败 |
| [阶段刷新与日志](../../../internal/application/usecase/release_order_pipeline_stage.go#L270)、[流式读取](../../../internal/application/usecase/release_order_log_stream.go#L223) | BuildURL、Stage 标识、游标 → 阶段、日志、下一偏移 | [阶段日志](../../../internal/infrastructure/jenkins/client.go#L411)可回退控制台。保留来源与截断状态；日志不可用不等于任务失败 |
| [产出扫描](../../../internal/application/usecase/release_order_track.go#L523) | 成功构建的日志 → 去重 URL | 缺日志可无记录，登记异常仅告警。v2 按产出契约登记并核验，禁止由日志推导不可变身份 |
| [取消](../../../internal/application/usecase/release_order.go#L2557) → [客户端](../../../internal/infrastructure/jenkins/client.go#L538) | 优先停止构建，否则取消队列 | 失败只产生说明，本地仍可能取消。v2 区分请求与确认，按外部引用复查 |

## 模拟调用与复测

[新增 httptest](../../../internal/infrastructure/jenkins/release_baseline_test.go)始终返回 201，记录 POST 路径。正常无参只请求 build，正常带参只请求 buildWithParameters，逗号值拆成重复表单项。首次缺 Location 时，无参又提交 buildWithParameters，返回第二个队列地址；带参只请求一次并返回错误。实测的是两次提交请求，**未证明发生两次构建**。P3-10 在结果不明时不自动换端点重投；P4-22 负责核对及人工处置。

```sh
go test -mod=readonly -count=3 -run 'JenkinsSubmissionBaseline|PipelineScriptParamSnapshots|GetJobParamSet|GetBuildStageLog|GetBuildConsoleText|GetPipelineStageLog.*Jenkins|JenkinsRuntimeParams|ChoiceCandidateMismatch|ArtifactURLFromJenkinsLog|SchedulerBaseline' ./internal/infrastructure/jenkins ./internal/application/usecase
```

Windows amd64、Go 1.25.14，15 个顶层测试三轮通过。另含参数发现、动态候选、阶段日志降级、控制台清理、运行时参数、URL 扫描、超时和取消模拟。未验证真实插件版本、权限环境、crumb 重试和队列最终去重效果。
