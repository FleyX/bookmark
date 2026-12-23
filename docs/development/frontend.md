# 前端开发

先按[本地开发](README.md)启动隔离站点。只调试前端时，确认已有独立的 Go API，然后在 `frontend/` 执行 `pnpm install --frozen-lockfile` 和 `pnpm dev`。默认端口和代理由 [Vite 配置](../../frontend/vite.config.js)定义。

## 页面和数据流

- [入口](../../frontend/src/main.js)注册组件库、全局图标和消息服务。组件使用 `this.$message` 等实例方法，工具和 store 从 ant-design-vue 导入消息服务。根字号为 100px，0.16rem 对应 16px。
- [路由](../../frontend/src/router/index.js)处理登录跳转和会话超时。后台入口根据当前账号显示。插件登录流程见[插件开发](extension.md)。
- [HttpUtil](../../frontend/src/util/HttpUtil.js)添加 API 前缀与令牌，统一处理错误。例如 `await HttpUtil.get("/searchEngine/list")` 直接返回搜索引擎列表。文件上传参考[书签导入](../../frontend/src/components/main/things/AddBookmark.vue)。
- [状态入口](../../frontend/src/store/index.js)编排登录前后初始化与退出。书签树按账号和版本缓存，持久化前参考 [treeData](../../frontend/src/store/treeData.js) 的转换逻辑。
- 关于页读取 `/static/version.json`。Vite 开发服务器与构建产物使用 [统一版本文件](../../backend/version.json)，集成站点由 Go 提供相同地址。GitHub 客户端 ID 优先读取本站配置，仅开发模式回退到 `VITE_GITHUB_CLIENT_ID`。

## 验证

在 `frontend/` 运行 `pnpm build` 和 `pnpm lint`。改动搜索或缓存时，可先用 `node scripts/verify-search.mjs` 和 `node scripts/verify-cache-sync.mjs` 快速检查，再按[改动范围](README.md#按改动范围验证)运行书签树集成测试。修改页面、插件或 API 交互时，按[插件联调](extension.md#联调)检查用户操作和刷新后的结果。
