# GOS Release Frontend

Vue 3 + Vite + TypeScript + Ant Design Vue。使用 Node.js `^20.19.0 || >=22.12.0` 和 npm。参见[前端规范](../docs/development/frontend.md)及[测试要求](../docs/development/testing.md)。

## 启动
```bash
cd frontend
npm ci
npm run dev
```

默认端口 5174，开发后端为 `http://127.0.0.1:8081/`（见 `.env.development`）。本地覆盖可使用未跟踪的 `.env.development.local`，生产默认同源。所有 VITE_ 变量对客户端可见。

默认 `npm run dev` 关闭热更新；`npm run dev:hot` 启用热更新。只在本机调试时可追加 `-- --host 127.0.0.1`。Windows PowerShell 如限制脚本，请用 `npm.cmd`。

## 验证（在 frontend 目录）

```bash
npm test
npm run typecheck
npm run build
```

## License

MIT License. See [`../LICENSE`](../LICENSE).
