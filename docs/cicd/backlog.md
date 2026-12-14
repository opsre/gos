# P1–P5 开发任务规划

[开发入口](README.md) · [阶段出口及 A1–A7](roadmap.md) · [P0 分析](p0-analysis/tasks.md)

以下 91 项沿用[原任务编号](https://github.com/opsre/gos/blob/628d49e0/docs/cicd/backlog.md)。按[决策 002](../decisions/002-v2-replacement.md)，取消强制旧上报兼容、双写、历史回填和双轨灰度，原编号转为新契约、数据保护或切换验证。候选扩展须单独确认。

## [P1 · 独立制品中心](https://github.com/opsre/gos/milestone/2)

前置：[P0 评审通过](p0-analysis/design.md)。先定独立契约与存储，再接登记、查询和管理。

| 编号 | 任务 | 可核对的结果 |
| --- | --- | --- |
| [P1-01](https://github.com/opsre/gos/issues/28) | 制品领域模型 | 评审 ID、具名产出、同内容多来源、缺执行 ID 的登记策略及 API 样例 |
| [P1-02](https://github.com/opsre/gos/issues/29) | 独立存储与初始化 | SQLite、MySQL 空库可重复初始化；约束并发登记，无需 v1 表 |
| [P1-03](https://github.com/opsre/gos/issues/30) | 镜像管理 | 按仓库与 digest 固定内容；标签移动不改历史 |
| [P1-04](https://github.com/opsre/gos/issues/31) | 文件管理 | 记录对象定位、格式、大小与 SHA-256，支持非压缩文件 |
| [P1-05](https://github.com/opsre/gos/issues/32) | 登记与上报 | v2 API 可幂等重放，冲突拒绝，制品与来源一致提交，不双写旧表 |
| [P1-06](https://github.com/opsre/gos/issues/33) | 多产出关联 | 同一次 CI 的 JAR 和镜像可独立取回，缺少必需结果时明确报错 |
| [P1-07](https://github.com/opsre/gos/issues/34) | 外部制品登记 | 无 CI 记录也可登记，来源与操作者可追溯 |
| [P1-08](https://github.com/opsre/gos/issues/35) | 来源与版本追溯 | 能定位代码、执行、仓库，发布单清理后仍有来源快照 |
| [P1-09](https://github.com/opsre/gos/issues/36) | 完整性与不可变性 | 内容不符、不可访问及未核验状态可区分，不允许静默替换 |
| [P1-10](https://github.com/opsre/gos/issues/37) | 来源可信度 | 区分外部声明、已核验和证据不足；不能证明的输入不准部署，不自动回填历史 |
| [P1-11](https://github.com/opsre/gos/issues/38) | 制品中心与查询 | 按应用、类型、版本、来源过滤；接口和详情页结果一致 |
| [P1-12](https://github.com/opsre/gos/issues/39) | 权限与生命周期 | 越权读写被拒，凭据不回显，已被引用的历史记录受保护 |
| [P1-13](https://github.com/opsre/gos/issues/40) | 单元与集成验证 | 在空库回放 A1、外部登记、并发冲突与事务失败 |

## [P2 · 制品驱动发布](https://github.com/opsre/gos/milestone/3)

前置：P1 可信制品。用最小执行端口和模拟实现验证业务，P3 接厂商，P4 统一调度。禁止增加临时派发器或依赖旧路径。

| 编号 | 任务 | 可核对的结果 |
| --- | --- | --- |
| [P2-01](https://github.com/opsre/gos/issues/41) | CI 结果关联 | 从执行实例找到具名制品；纯检查任务允许无产出 |
| [P2-02](https://github.com/opsre/gos/issues/42) | CD 输入模型 | 定义必需项、数量、类型和固定摘要，不依赖 CI 工作区 |
| [P2-03](https://github.com/opsre/gos/issues/43) | 选品与参数映射 | 按产出名或显式选择绑定，拒绝歧义及隐式 latest |
| [P2-04](https://github.com/opsre/gos/issues/44) | 兼容性校验 | 类型、格式、架构、目标环境或权限不符时不调用执行器 |
| [P2-05](https://github.com/opsre/gos/issues/45) | 完整发布 | CI 成功且所需制品就绪才进入 CD |
| [P2-06](https://github.com/opsre/gos/issues/46) | 仅构建 | 登记结果，不产生部署副作用 |
| [P2-07](https://github.com/opsre/gos/issues/47) | 仅部署 | 从已有制品直接部署，构建调用数为零 |
| [P2-08](https://github.com/opsre/gos/issues/48) | 跨环境晋级 | 审批前冻结摘要与配置；执行前复核，输入改变重新审批 |
| [P2-09](https://github.com/opsre/gos/issues/49) | 历史回滚 | 创建新部署记录；配置、数据库和外部状态限制可见 |
| [P2-10](https://github.com/opsre/gos/issues/50) | 多制品部署 | 按输入名绑定，缺一必需项则整次部署不启动 |
| [P2-11](https://github.com/opsre/gos/issues/51) | 发布单创建与详情 | 显示模式、选品、来源与最终输入快照 |
| [P2-12](https://github.com/opsre/gos/issues/52) | 部署历史与环境版本 | 区分期望版本和最近一次成功版本，失败不冒充已上线 |
| [P2-13](https://github.com/opsre/gos/issues/53) | 交付契约验证 | 不启动旧执行链路，验证 A1–A6、调用次数和拒绝时零外部提交 |

## [P3 · 能力中心与执行器](https://github.com/opsre/gos/milestone/4)

前置：P2 证明交付路径。01–07 能力模型，08–16 适配层，17–22 公共能力和管理。

| 编号 | 任务 | 可核对的结果 |
| --- | --- | --- |
| [P3-01](https://github.com/opsre/gos/issues/54) | 能力领域模型 | 区分能力、实现、执行器实例和内部步骤 |
| [P3-02](https://github.com/opsre/gos/issues/55) | 注册与分类 | 能按标识查询启用的能力及用途 |
| [P3-03](https://github.com/opsre/gos/issues/56) | 版本管理 | 既有运行引用固定版本，停用不改历史 |
| [P3-04](https://github.com/opsre/gos/issues/57) | 输入输出 Schema | 同一份定义可用于表单、API 与参数校验 |
| [P3-05](https://github.com/opsre/gos/issues/58) | 校验与参数映射 | 标准 Key、原生参数及制品引用可映射，冲突明确报错 |
| [P3-06](https://github.com/opsre/gos/issues/59) | 能力绑定 | 同能力可切换满足契约的实现，已运行实例不变 |
| [P3-07](https://github.com/opsre/gos/issues/60) | 权限与隔离 | 按应用、环境、实例与凭据引用授权 |
| [P3-08](https://github.com/opsre/gos/issues/61) | 统一 Executor 接口 | 明确提交、查询、终态和外部引用的语义 |
| [P3-09](https://github.com/opsre/gos/issues/62) | 执行器注册与发现 | 重复标识、实例不可用和未知类型有明确错误 |
| [P3-10](https://github.com/opsre/gos/issues/63) | Jenkins 适配 | 复用原生 Job，追踪队列到构建；内部 Stage 不当作独立可调度节点 |
| [P3-11](https://github.com/opsre/gos/issues/64) | ArgoCD 适配 | 分别记录同步与健康状态，不能只看触发结果 |
| [P3-12](https://github.com/opsre/gos/issues/65) | GitOps 封装 | 记录变更提交与目标 revision，核对自动同步与审批顺序 |
| [P3-13](https://github.com/opsre/gos/issues/66) | GOS Agent 适配 | 模拟任务接收、执行与断连后的状态核对 |
| [P3-14](https://github.com/opsre/gos/issues/67) | 状态转换 | 保留原始状态，未知结果不当成功 |
| [P3-15](https://github.com/opsre/gos/issues/68) | 日志与进度 | 跟踪节点与内部步骤，日志脱敏并可续读 |
| [P3-16](https://github.com/opsre/gos/issues/69) | 支持能力声明 | 查询、取消、恢复等按实现声明，不支持时明确拒绝 |
| [P3-17](https://github.com/opsre/gos/issues/70) | 内置审批 | 批准、拒绝、撤销可审计 |
| [P3-18](https://github.com/opsre/gos/issues/71) | 通知 | 按事件幂等投递并记录结果 |
| [P3-19](https://github.com/opsre/gos/issues/72) | HTTP 请求（暂缓，按需另启） | 先评审授权、目标限制、超时及脱敏 |
| [P3-20](https://github.com/opsre/gos/issues/73) | 自定义脚本（暂缓，按需另启） | 先评审隔离、最小权限、资源与执行限制 |
| [P3-21](https://github.com/opsre/gos/issues/74) | 能力调试 | 隔离测试契约、异常和实现替换，不调用真实发布环境 |
| [P3-22](https://github.com/opsre/gos/issues/75) | 能力中心界面 | 可查看契约、适配器支持范围和绑定；受权限限制 |

## [P4 · 通用调度引擎](https://github.com/opsre/gos/milestone/5)

前置：[P3 常规任务验收](p3-capabilities/acceptance.md)。P3-19、20 暂缓，不阻塞本阶段。01–06 定义，07–14 调度，15–22 可靠性，23–28 业务接入。可靠性验证前不接生产任务。

| 编号 | 任务 | 可核对的结果 |
| --- | --- | --- |
| [P4-01](https://github.com/opsre/gos/issues/76) | 工作流模型 | 描述流程与运行实例，不要求编写专有语言 |
| [P4-02](https://github.com/opsre/gos/issues/77) | 节点模型 | 固定能力版本、输入输出及失败策略 |
| [P4-03](https://github.com/opsre/gos/issues/78) | 依赖关系 | 区分数据依赖与执行先后，阻止悬空引用 |
| [P4-04](https://github.com/opsre/gos/issues/79) | 环检测 | 提交前拒绝环并定位节点 |
| [P4-05](https://github.com/opsre/gos/issues/80) | 版本管理 | 编辑模板不影响已发布版本 |
| [P4-06](https://github.com/opsre/gos/issues/81) | 配置快照 | 重启后可恢复同一配置与输入引用 |
| [P4-07](https://github.com/opsre/gos/issues/82) | 执行计划 | 固定输入生成可复核计划，核心不按厂商分支 |
| [P4-08](https://github.com/opsre/gos/issues/83) | 状态机 | 定义合法转换与终态，拒绝迟到事件的回退 |
| [P4-09](https://github.com/opsre/gos/issues/84) | 串行调度 | 前序未满足时不派发 |
| [P4-10](https://github.com/opsre/gos/issues/85) | 并行调度 | 独立分支可并发，汇合只触发一次 |
| [P4-11](https://github.com/opsre/gos/issues/86) | 条件分支 | 记录条件输入、判断结果和跳过原因 |
| [P4-12](https://github.com/opsre/gos/issues/87) | 上下文传递 | 强类型引用，节点之间无意外覆盖 |
| [P4-13](https://github.com/opsre/gos/issues/88) | 制品绑定 | 运行时按固定 ID 与摘要解析输入 |
| [P4-14](https://github.com/opsre/gos/issues/89) | 并发与资源隔离 | 同环境冲突任务按策略排队或拒绝 |
| [P4-15](https://github.com/opsre/gos/issues/90) | 状态持久化 | 节点、尝试、请求标识、外部引用均可回查 |
| [P4-16](https://github.com/opsre/gos/issues/91) | 失败重试 | 区分可重试与不可重试，保留每次尝试 |
| [P4-17](https://github.com/opsre/gos/issues/92) | 超时处理 | 超时不等于外部失败，不盲目重发 |
| [P4-18](https://github.com/opsre/gos/issues/93) | 取消 | 停止新派发，区分取消请求与实际结果 |
| [P4-19](https://github.com/opsre/gos/issues/94) | 暂停与恢复 | 恢复不重复已完成节点 |
| [P4-20](https://github.com/opsre/gos/issues/95) | 服务重启恢复 | 接管在途任务前校验执行归属与外部状态 |
| [P4-21](https://github.com/opsre/gos/issues/96) | 幂等保护 | 重复触发、回调和多实例竞争不重复推进 |
| [P4-22](https://github.com/opsre/gos/issues/97) | 外部任务核对 | 无法确认时转待核实并审计人工处理 |
| [P4-23](https://github.com/opsre/gos/issues/98) | 审批接入 | 所有入口遵守相同门禁 |
| [P4-24](https://github.com/opsre/gos/issues/99) | 通知接入 | 重复事件不重复通知 |
| [P4-25](https://github.com/opsre/gos/issues/100) | 定时接入 | 到期复核权限与状态，防止多次触发 |
| [P4-26](https://github.com/opsre/gos/issues/101) | 发布模板接入 | v2 模板生成确定性计划，非法依赖可定位，不自动转换旧模板 |
| [P4-27](https://github.com/opsre/gos/issues/102) | 发布单接入 | 可追踪订单、工作流、节点、外部执行关系 |
| [P4-28](https://github.com/opsre/gos/issues/103) | 执行详情与日志 | 可见内部步骤，仅展示支持的控制操作；通过 A7 故障演练 |

## [P5 · 整合与发布](https://github.com/opsre/gos/milestone/6)

前置：P4 故障演练通过。核查入口和单一派发权，再做全量验收和发布评审。

| 编号 | 任务 | 可核对的结果 |
| --- | --- | --- |
| P5-01 | 模板重建 | 以业务样例重建 v2 模板，审查计划、权限与输入，不依赖旧解析器 |
| P5-02 | 在途任务与历史保护 | 盘点、冻结、核对、留存，禁止直接接管旧任务或根据旧 URL 推断摘要 |
| P5-03 | 配置与数据库隔离 | 从空库初始化，核对备份可恢复；可选导入另行确认 |
| P5-04 | 单引擎切换 | 移除剩余旧入口与旧调度依赖，验证冻结、唯一派发方及停止接单 |
| P5-05 | OpenAPI | 覆盖能力发现、流程配置、校验、计划预览与错误说明 |
| P5-06 | MCP | 复用应用授权与审计，不绕开准入 |
| P5-07 | Agent 组装 | 用开放接口创建配置；客户端离线后平台独立推进 |
| P5-08 | 权限审计 | 复核 UI/API/MCP 等价约束、操作来源和脱敏 |
| P5-09 | 前端整合 | 验证从选品到部署记录的完整操作 |
| P5-10 | 性能并发 | 先定容量目标，再记录负载、瓶颈与结果 |
| P5-11 | 全量回归 | A1–A7 及保留的业务场景逐项附证据，核对废弃路径已移除 |
| P5-12 | 切换与恢复演练 | 在隔离副本验证外部状态核对、在途处置、原版本恢复 |
| P5-13 | 用户与开发文档 | 不兼容变更、重建步骤、接口示例、已知限制与运维手册 |
| P5-14 | 镜像及部署验证 | 从候选提交构建，在隔离环境验证全新安装和切换 |
| P5-15 | 正式发布 | 负责人确认后合入主线，标记 v2.0.0、发布镜像、上线并核查 |
