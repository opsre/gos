# P0-06 · 参数的来源、优先级与归属

[任务 #20](https://github.com/opsre/gos/issues/20) · [P0](tasks.md) · 基线 85ae0138

v1 没有单一的优先级列表。创建时解析、执行时补值和展示各有入口。以下记录的是调用点的规则，不承诺对所有组合保留。

| 时点与证据 | 实际选择顺序 | v2 归属 |
| --- | --- | --- |
| [输入匹配与物化](../../../internal/application/usecase/release_order.go#L1266) | 按 CI 再 CD 遍历，作用域内依赖模板顺序。release_input 先匹配 scope + Key + 原生名，再按 scope + Key；fixed 取固定值；空值不写 | 能力输入按名称和类型显式绑定，重复或歧义先拒绝 |
| [CI 引用和内置字段](../../../internal/application/usecase/release_order.go#L1351) | ci_param 优先已解析 CI 源值，缺失再查标准字段；builtin 优先标准字段，再按定义 ID 取执行器默认值，制品 URL 排除默认值 | 区分制品输入、参数输入和运行时输出，禁止平台版本字段由工具默认值填充 |
| [创建标准字段](../../../internal/application/usecase/release_order.go#L1472) | 镜像字段先已解析 CD，再 CI，最后订单入参；应用仓库地址取应用；制品 URL 只读 CI；制品目录取应用 | 代码来源、应用配置、产出定位分开存储 |
| [仓库信息](../../../internal/application/usecase/release_order.go#L1379) | 应用目录与绑定仓库提供存储参数；凭据也可参与解析 | 只存授权范围内的凭据引用，执行时解析，禁止明文进入审批、快照、日志和模型 |
| [Jenkins 表单](../../../internal/application/usecase/release_order.go#L3406) | 先拷贝同 scope 非空原生参数；无模板返回。有模板时 CD 的 CI_JOB / CI_BUILD 运行值可覆盖；其他已填同名值保留，[补值](../../../internal/application/usecase/release_order.go#L3522)仍缺必填则报错 | 执行器映射原生参数；上游执行引用仅用于追踪，不是内容身份 |
| [ArgoCD 版本](../../../internal/application/usecase/release_order_argocd.go#L709) | CI 的 image_version/image_tag → CD → 任意作用域 → Jenkins CI 构建号 → 订单 ImageTag。同 scope 按输入列表首个非空匹配 | CD 必须消费选定的 image ID 和 digest，目标配置独立固定 |
| [进度展示](../../../internal/application/usecase/release_order_value_progress.go#L195)与 [GitOps 消息](../../../internal/application/usecase/release_order_argocd.go#L786) | 展示、提交消息、Hook 可派生字段，不能由展示值反推实际内容 | 展示以已固定输入及真实输出为准，不允许反向覆盖执行上下文 |

## 两个复现

[组合实验](../../../internal/application/usecase/release_order_parameter_baseline_test.go)直接调用物化、订单参数组装、仅使用快照的 Jenkins 表单分支与 ArgoCD 解析器，不创建真实任务。

1. 镜像：CI 的 image_tag 为 ci-tag，CD 先固定同名键为 cd-tag，再用 builtin 引用它。生成的 TARGET 是 cd-tag，而同一参数集的 ArgoCD 解析结果为 ci-tag。移除参数，CI 构建地址末尾为 42 时，构建号优先于订单标签。v2 拒绝歧义，不能依赖模板行顺序。
2. 文件：CI 的 gos_artifact_url 映射到 UPLOAD；CD 用 ci_param 将该值映射到 DOWNLOAD。两者相同，但这里没有查制品元数据或验证文件。v2 将其拆为具名 file 输出和输入，以 ID + SHA-256 固定；仓库目录属于配置。

```sh
go test -mod=readonly -count=3 -run 'ReleaseParameterBaseline|MaterializeCreateTemplateParams|GOSArtifactURL|GOSArtifactPath|ValueProgressUsesExecutorDefault|JenkinsRuntimeParams|NormalizeReplayCDParamOverrides' ./internal/application/usecase
```

Windows amd64、Go 1.25.14，20 个顶层测试三轮通过。含默认值、重放覆盖限制、Hook 与进度显示。未验证 UI 所有可配置组合、实际文件或远端仓库；不据此推断真实部署发生了版本偏移。
