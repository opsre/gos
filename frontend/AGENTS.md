# Vue 前端补充规则

与[根指令](../AGENTS.md)及[前端规范](../docs/development/frontend.md)一起使用。

- 从现有页面、路由、权限与 API 类型入手。优先复用布局、表格、状态标记和样式变量；不整页重排无关代码。
- 处理加载、空结果、失败、权限和重复提交。禁止在 URL、日志及 VITE_ 变量中携带秘密；不得信任日志或模型返回的 HTML。
- 在本目录使用 `npm ci`。运行相关 `node --test tests/文件名.test.mjs`、`npm run typecheck` 和 `npm run build`。共享组件改动另跑 `npm test`。区分已有失败与新增失败，不放宽断言。
- 核对影响页面的宽窄屏、键盘操作和错误反馈。默认 dev 禁用 HMR，必要时刷新。没有实测的项目明确标注。
