# P1-02 · 独立存储

[领域契约](contract.md) · [#29](https://github.com/opsre/gos/issues/29) · [DDL](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry_schema.go) · [写入](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry.go) · [双库测试](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry_test.go)

## 边界

- 入口为 NewArtifactRegistry 和 InitSchema；P1-05 已接入服务启动，新增 artifact_attempt 保存上报授权。制品表不依赖旧发布管理器或旧表，开发验证使用独立空库。初始化可重跑，按依赖顺序补齐中断后未创建的表，不修复未知旧结构。SQLite 连接须逐连接启用 foreign_keys；MySQL 8.4 使用 InnoDB 与 utf8mb4_bin。时间为 UTC Unix 纳秒。
- artifact_registration 以应用、主体、登记键唯一，保留规范请求指纹和原始回执。artifact_content 按应用、类型和 SHA-256 唯一；artifact_location 按内容、仓库、定位指纹唯一，复用前比较原文。artifact_origin 保存具名产出、声明和首个请求，缺摘要时内容和位置均为 NULL。每个新来源追加一条 artifact_check 初始记录，不代表已核验。
- 写入先争取唯一键，冲突读取胜出记录再比较。MySQL 用当前读，SQLite 先写后读。只对明确可回滚的锁竞争有限重试；提交结果未知时由调用方使用同请求键核对，不能擅自换键。外部仓库访问不放在事务内。
- 回执和声明的 JSON 编码参与幂等判定，改动字段或序列化方式需同步处理已有数据。登记方法是受信任的存储边界，不能由 HTTP 绕过应用授权直接调用。后续读写必须带应用范围。已引用的原始证据不级联删除。

## 验证

```sh
go test -mod=readonly -count=5 -shuffle=on -run TestArtifactRegistry ./internal/infrastructure/persistence/sqlrepo
```

SQLite 使用临时文件。仅在专用 MySQL 8.4 测试实例中设置 GOS_ARTIFACT_TEST_MYSQL_DSN，必须为回环 IP 的 TCP 连接，不指定库名；账号只授权测试库前缀。测试创建并在结束时删除自己生成的 gos_artifact_test_ 随机库，未配置则跳过 MySQL 子项。不要提供业务数据库连接。

Windows amd64、Go 1.25.14、SQLite 与隔离 MySQL 8.4.5 已验证：空库重复初始化，关闭连接后按键重放，批次后项冲突回滚，8 路并发同键，异键同来源复用与冲突裁决，跨应用大小写隔离，外部缺摘要及同内容多来源。未覆盖真实仓库、进程强停及部署行为。
