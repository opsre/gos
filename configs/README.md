# Config Usage

## 基本原则

- 不要把真实密码、Token、DSN、内网 IP 或生产地址提交到仓库。
- 服务端直接运行时读取 JSON 配置文件；Docker 镜像由 `docker/entrypoint.sh` 从环境变量生成运行时配置。
- 默认路径为 `configs/config.local.private.json`。`config.local.json` 及 `config.production.json` 是受版本控制的模板，不要在其中填入真实值。
- 需要切换配置时，使用启动参数 `-config` 指定文件路径。

## Local

从仓库根目录执行。仅首次复制，已有私有配置不要覆盖；PowerShell 可用 `Copy-Item` 代替 `cp`。

```bash
cp configs/config.local.json configs/config.local.private.json
# 编辑私有副本：设置 auth.admin_password、security.encryption_key 后启动
go run ./cmd/server -config configs/config.local.private.json
```

默认使用 SQLite；首次启动自动创建 `data/demo.db` 和表。已有数据库先备份，保持原加密密钥（[旧配置迁移](../docs/development/security.md)），修改初始化密码不会重置已有管理员。需要 MySQL 时在私有副本中同时设置 `database.driver` 和 `database.mysql_dsn`。仅本机调试可将 `server.addr` 设为 `127.0.0.1:8081`。

## Production

先复制并编辑本地私有配置：

```bash
cp configs/config.production.json configs/config.production.private.json
```

重点检查：

- `database.mysql_dsn`
- `jenkins.*`
- `release.*`
- `auth.admin_password`
- `security.encryption_key`

然后启动：

```bash
go run ./cmd/server -config configs/config.production.private.json
```

## Docker

单容器通过环境变量注入；Compose 从本地 `.env` 读取，首次从 `.env.example` 复制并填写必需项。不要用示例值启动共享环境。生产使用 `docker compose -f docker-compose.prod.yml up -d --build` 前先核对端口、备份、持久卷及访问控制。示例见[根目录说明](../README.md)。

私有副本仅限本机开发；生产优先使用密钥管理服务。不要将本地私有文件 COPY 进镜像。运行时生成的 config.runtime.json 也不得提交。

## Notes

- 生产环境请在部署系统、密钥管理系统或本地私有配置中保存真实值，不要提交到 Git。
- `security.encryption_key` 用于加密 Agent Token、GitOps / ArgoCD 凭据、通知源 Secret。
- `config.production.json` 中的敏感字段默认留空，启动前必须在私有配置中填写。
- 当 `jenkins.enabled=true` 且 `jenkins.startup_check_enabled=true`，服务启动时会先检查 Jenkins 连通性。
- ArgoCD 与 GitOps 实例改为数据库管理，不再要求在配置文件中维护默认实例。
- 服务会后台定时拉取数据库中 `active` 的 ArgoCD 实例应用信息并写入数据库。
