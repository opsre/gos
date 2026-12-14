# 验证与交付

先在干净、隔离的环境记录改动前基线。使用 [go.mod](../../go.mod) 和 [前端包清单](../../frontend/package.json) 对应的工具。以下命令均从仓库根目录开始，PowerShell 可用 `npm.cmd`。

```bash
go test ./...
node --test "tests/*.test.mjs"
```

Go 测试可先运行受影响包。根目录 Node 测试检查协作入口、Markdown 相对链接、忽略规则、配置模板、已知敏感内容及脚本。需要 Git 工作副本。不要把生产配置或个人数据库作为夹具。

```bash
cd frontend
npm ci
npm test
npm run typecheck
npm run build
```

前端构建不能代替类型检查。页面变更另查手动登录、权限、深链、异常反馈和相关视口；验证外部集成用本地模拟端点。Docker 相关变更在隔离环境以测试配置运行 `docker compose config --quiet` 及镜像构建，避免输出展开后的环境值。

记录命令、版本、失败用例及前后差异，不跳过存量失败。治理前的基线（提交 `a1713007`，Node 22.22.2）：前端 282 项中 11 项失败，类型检查 112 条错误。这里只用于对照，不是允许失败的阈值；最新结果以对应 Issue 为准。

交付前检查 `git status -sb`、`git diff --check` 和暂存差异。明确区分已通过、已有失败、新增失败、未执行及其原因。
