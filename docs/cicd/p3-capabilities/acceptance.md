# P3 · 能力中心与执行器阶段验收

2026-12-15 · [开发入口](../README.md) · [里程碑](https://github.com/opsre/gos/milestone/4) · [任务 #54–#75](../backlog.md) · [P2 验收](../p2-delivery/acceptance.md)

以 d41ce900 为起点，主体实现到 ea6b23e3。20 项常规任务已按隔离契约验证；2 项候选仅列评审要求，不提供执行能力。没有切换现有发布调度器，不能从此目录运行生产发布。

## 能力与执行边界

- [注册与版本](../../../internal/domain/capability/catalog.go)：能力是版本化业务契约；实现选择一个平台维护的原生操作；实例定位适配器和凭据引用。注册表是进程内索引；发布不可覆盖、停用不改已持有的快照。历史定义跨重启的保存、计划归档及唯一派发在 P4 接入，不把内存索引当持久历史。
- [字段](../../../internal/domain/capability/schema.go)支持文本、整数、布尔与选项。制品是独立输入输出，按名称保留来源、位置与摘要，不能用标量代替。平台 Key 与原生名一对一映射，冲突拒绝。P2 负责制品核验，P3 的形状校验不构成部署授权。
- [绑定](../../../internal/application/capability/access.go)：按应用、环境、目标、契约、实现、实例和凭据引用复核。DeploymentRules 将绑定版本投影到 P2 审批规则。仅调整实例、凭据引用或映射也会改变指纹。换绑后不能按旧配置发起新提交，已提交的记录按原实例复核，仍检查即时授权。
- [执行端口](../../../internal/domain/execution/executor.go)只处理单次尝试。受理必须有外部引用；未知不等于失败；[操作入口](../../../internal/application/execution/session.go)先验证作用域、原尝试及支持范围。原生 Stage 只能观察。提交前的持久认领、审批和结果核对必须由调用方负责；Session 不是派发器或幂等存储。
- [审批](../../../internal/application/delivery/decision.go)与提交竞争同一发布单版本，记录操作人、指纹及决定；[通知](../../../internal/application/delivery/notice.go)按应用、事件和渠道唯一认领，delivery_notice 记录结果，不保存正文、URL 或凭据。重启后未确认结果不重投。事务内事件生成、通知待办和人工核对仍属 P4。

## 适配验证

| 实现 | 隔离证据 | 未覆盖 |
| --- | --- | --- |
| [Jenkins](../../../internal/infrastructure/execution/jenkins_test.go) | 本机 HTTP 模拟完整 Job；一次 POST，缺 Location 或异站地址待核实。队列到构建核对编号，单独读取 Stage。 | 真实插件、认证和 crumb、制品上报及取消。当前仅支持普通构建参数。 |
| [GitOps](../../../internal/infrastructure/execution/gitops_test.go) | 模拟审批、基准与目标树，写入前拒绝未批或漂移；手动按提交 SHA 同步，自动模式不重复触发。 | 真实 Git 写入、变更渲染、自动同步策略发现及基准原子比较由受信端口实现。 |
| [ArgoCD](../../../internal/infrastructure/execution/argo_test.go) | 模拟同一应用、尝试与修订。同步、健康与操作独立，失败优先，证据不全不判成功。 | 未连接集群；真实操作与尝试关联须由 ArgoAPI 提供，缺失不能推断。 |
| [GOS Agent](../../../internal/infrastructure/execution/agent_test.go) | 模拟任务接收后响应丢失、离线及恢复；按同一尝试查询，未知状态不成功。 | 未连接真实任务通道，不执行任意脚本。 |

[隔离调试](../../../internal/application/execution/sandbox_test.go)覆盖映射、授权、查询、换绑与撤权。日志按完整行脱敏后每次最多返回 100 行；按引用和已读前缀核对游标。单次读取上限 4 MiB，超限拒绝；未换行的末行暂不返回。规则匹配不能识别任意秘密，仍需源端过滤。

## 只读目录

[组件管理 → 能力中心](../../../frontend/src/views/capability/CapabilityCenterView.vue) 路径 /components/capabilities。GET /api/v2/capabilities 需要全局 capability.view；逐绑定检查 release.view 的应用环境范围。返回启用的内置契约、适配支持和可见绑定，不返回凭据引用和原生操作。列表为小型完整目录，无分页；401 未登录、403 无权、500 服务错误。无写路由与 MCP 执行工具。

可在隔离配置的顶层声明 capability_bindings；默认未配置任何实例。下例仅用于显示，不实例化客户端或发起构建。应用环境 ID 需匹配授权范围，所有引用使用精确版本。

```json
{
  "capability_bindings": [{
    "Target": {"App":"shop","Environment":"stage","Resource":"api"},
    "Implementation": {
      "Ref":{"Key":"native-build","Version":"v1"},
      "Contract":{"Key":"build.app","Version":"v1"},
      "Adapter":"jenkins","Operation":"compile"
    },
    "Instance":{"Key":"sandbox","Version":"v1"},
    "credential_ref":"sandbox-ref",
    "Mapping":[{"Key":"revision","Native":"GIT_REF"}]
  }]
}
```

## 回归

Windows amd64、Go 1.25.14、Node 22.22.2，测试使用隔离数据。MySQL 环境参照 [P1 说明](../p1-artifacts/storage.md)。

```sh
go test -mod=readonly -shuffle=on -count=5 ./internal/application/capability ./internal/domain/capability ./internal/domain/execution ./internal/application/execution ./internal/infrastructure/execution ./internal/application/delivery
go test -mod=readonly -count=3 -v -run TestDeliveryStore ./internal/infrastructure/persistence/sqlrepo
go test -mod=readonly -count=1 ./...
go vet -mod=readonly ./...
node --test "tests/*.test.mjs"
```

相关 Go 包五轮通过，SQLite 和临时 MySQL 8.4.5 各三轮，含重开后通知结果不明不重投。全量 Go 24 包通过、25 包无测试文件，vet 和根目录 Node 18/18 通过。Swagger 采用 swag v1.16.6 的 --parseDependencyLevel 1 --propertyStrategy pascalcase，只引入新路由和 13 个依赖定义。

前端 npm ci --offline、npm run build、node --test tests/capability-center.test.mjs 通过。Chrome 使用构建产物和模拟 /me、目录响应，1440×900 和 390×900 测试 Enter、Escape、长值、空态、403 和横向滚动。真实登录及实例联调未测。npm test 266/277 通过；对比 [P1 基线](../p1-artifacts/acceptance.md)新增两项通过，11 个失败名称与改前独立导出版本一致。npm run typecheck 仍有 108 条错误，无新增页面或 API 文件报错。

## 单独评审项

- [#72 HTTP 请求](https://github.com/opsre/gos/issues/72)：建议首期只提供平台预注册业务连接器，不允许自由填写目的地址；需先明确目标授权、凭据范围、超时与响应限制、重定向策略、脱敏及结果核对。
- [#73 自定义脚本](https://github.com/opsre/gos/issues/73)：建议首期不开放。若确有需求，先确认受控来源与版本、审查、隔离环境、最小权限、资源与时间上限、审计与终止验证。

2026-12-15 负责人确认两项暂缓，保留在计划，移出 P3 里程碑，后续按实际需求另行决定。两项都未注册、未启用。下一阶段以已验证契约设计运行计划和唯一派发入口，A7、生产发布和主线合并不在本次验收内。
