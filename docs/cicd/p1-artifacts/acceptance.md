# P1-13 · 独立制品阶段验收

2026-12-14 · [#40](https://github.com/opsre/gos/issues/40) · [契约](contract.md) · [存储与测试环境](storage.md) · [计划](../backlog.md)

结论：P1 已在隔离环境验证 A1，可以进入 P2 模拟部署方案复核。此结论不表示现有生产流水线已改用制品中心，也不代表 A2–A7 已通过。开发起点 c4b6671d，功能截止 d251027e，验收提交另加双库回放测试。

## 回放与观察

- [A1 贯穿测试](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry_acceptance_test.go)：无 v1 发布、用户或流水线表。模拟生产端绑定尝试，登记 image 与 JAR，交换顺序重放，仍只有一份回执、两个具名结果；同摘要的文件和镜像不合并。外部导入复用内容，不继承来源和证据。验证有效、过期、停用与历史保留。
- [原子性与并发](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry_test.go)：重复初始化、连接重开、同键八并发、换键重放、不同摘要并发争用、第二项冲突整批回滚。固定镜像 digest 与对象版本，不用 URL 或标签代替内容。
- [入口](../../../internal/interfaces/http/artifact_registration_handler_test.go)：模拟会话进真实路由和 SQLite。无权限、无尝试、跨应用、跨仓库、伪造操作者、非法输入和撤权重放均拒绝；验证分页及缺证据声明。仅测试登记与查询，不授权进入部署。
- [可信度与停用](../../../internal/application/usecase/artifact_verify_test.go)：用模拟原始字节与来源证据区分内容不符、不可读、缺证据、自证、过期与已核验。所有拒绝均不能取得可消费来源。

## 环境与命令

Windows amd64、Go 1.25.14、Node 22.22.2，SQLite 临时库、MySQL 8.4.5 临时本机实例。MySQL 按[存储说明](storage.md)配置专用测试连接，核对输出含 mysql 子项而不是跳过。

```sh
go test -mod=readonly -count=3 -v -run TestArtifactAcceptanceA1 ./internal/infrastructure/persistence/sqlrepo
go test -mod=readonly -count=3 -run Artifact ./internal/domain/artifact ./internal/application/usecase ./internal/infrastructure/persistence/sqlrepo ./internal/interfaces/http ./internal/bootstrap
go test -mod=readonly -count=1 ./...
go vet -mod=readonly ./...
node --test "tests/*.test.mjs"
```

双库 A1 各三轮通过；制品相关测试通过；全仓 Go 17 包通过、24 包无测试文件，vet 通过。根目录 Node 18/18 通过。Swagger 使用 swag v1.16.6；常规命令未解析跨包引用，追加 --parseDependencyLevel 1 后只保留本次新增契约。

前端目录运行 npm run build、npm run typecheck、npm test，并单跑 artifact-center-menu、artifact-center-toolbar-style、artifact-repository-config-form 三组。构建和 14 个相关测试通过。Chrome 独立上下文加载构建产物，以模拟 /me 和目录接口测试 /artifacts，1440×900、390×900 均无水平溢出；键盘打开和关闭详情、空结果和 403 可识别。未测试实际登录与真实服务联调。

| 前端对照 | 改动前 c4b6671d（独立导出、npm ci） | P1 |
| --- | --- | --- |
| 全量测试 | 271/282 通过 | 264/275 通过 |
| 类型错误 | 112 | 108 |

两次失败的 11 个测试名称一致，涉及侧栏、应用导航与卡片、表格样式、Jenkins 管理及旧发布详情/审批；不作为新增失败，也不宣告全量通过。减少 7 项源于替换 10 项 v1 文件管理器交互测试，新增 3 项目录契约测试；另有 HTTP、双库及浏览器验证。旧类型报错中 4 条来自被替换的目录。

## 进入 P2 前的边界

P2 使用最小端口、受控仓库与模拟执行器；先验 A2–A6 的零调用拒绝、选品、晋级、回滚和配置审批。不调用旧发布管理器。真实生产尝试授权、远端仓库读取、来源证明服务和部署执行尚未连通；无有效证据时必须阻断。制品中心页面只提供查询和追溯，外部登记使用 HTTP，核验与停用为内部用例。无旧表回填、业务数据清理、生产发布或主线合并。
