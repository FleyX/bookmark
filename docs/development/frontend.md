# 前端开发

先按[本地开发](README.md)启动隔离站点。只调试前端时，确认已有独立的 Go API，然后在 `frontend/` 执行 `pnpm install --frozen-lockfile` 和 `pnpm dev`。默认端口和代理由 [Vite 配置](../../frontend/vite.config.js)定义。

## 页面和数据流

- [入口](../../frontend/src/main.js)只全局注册通用弹窗、IconFont 和消息服务。页面与组件从 `ant-design-vue/es/...` 和 `@ant-design/icons-vue/es/icons/...` 按需导入并局部注册，避免开发服务器预构建并下发整个组件库。组件使用 `this.$message` 等实例方法，工具和 store 从 ant-design-vue 导入消息服务。根字号为 100px，0.16rem 对应 16px。
- [首页](../../frontend/src/views/home/index.vue)等待全局配置和动态壁纸时使用纯色背景，未配置或请求失败才加载内置图。访客在当前页面切换默认引擎，登录用户使用个人设置。首次新增或编辑 Pin 时异步加载书签表单。
- [路由](../../frontend/src/router/index.js)处理登录跳转和会话超时，通过 `setLoginRedirect` 向请求工具注册登录跳转。避免请求工具反向导入路由入口，模板热更新后再打开懒加载页面可能会重复创建 Pinia。后台入口根据当前账号显示。插件登录流程见[插件开发](extension.md)。
- [HttpUtil](../../frontend/src/util/HttpUtil.js)添加 API 前缀与令牌，统一处理错误。例如 `await HttpUtil.get("/searchEngine/list")` 直接返回搜索引擎列表。文件上传参考[书签导入](../../frontend/src/components/main/things/AddBookmark.vue)。
- [状态入口](../../frontend/src/store/index.js)编排登录前后初始化与退出。书签树按账号和版本缓存。没有缓存时直接拉取带版本的快照，命中时先检查版本。首次初始化统一刷新一次 Pin。持久化前参考 [treeData](../../frontend/src/store/treeData.js) 的转换逻辑。
- 关于页读取 `/static/version.json`。Vite 开发服务器与构建产物使用 [统一版本文件](../../backend/version.json)，集成站点由 Go 提供相同地址。GitHub 客户端 ID 优先读取本站配置，仅开发模式回退到 `VITE_GITHUB_CLIENT_ID`。

## 验证

在 `frontend/` 运行 `pnpm build` 和 `pnpm lint`。改动搜索或缓存时，可先用 `node scripts/verify-search.mjs` 和 `node scripts/verify-cache-sync.mjs` 快速检查，再按[改动范围](README.md#按改动范围验证)运行书签树集成测试。修改页面、插件或 API 交互时，按[插件联调](extension.md#联调)检查用户操作和刷新后的结果。

### 首页加载复测

1. 在项目临时目录按[书签集成脚本](../../scripts/integration/verify-bookmarks.sh)建立独立 PostgreSQL 18 和上传目录，关闭外部背景下载。用 [Go 集成构建](../../scripts/build/build-go-site.sh)提供生产网页，另以 Vite 代理到同一 Go 服务。全部监听回环随机端口。先完整访问一次开发首页，待依赖预构建稳定后再采样。
2. 固定提交、浏览器版本、视口、设备、网络、壁纸文件和合成账号。记录目录、书签和 Pin 数量。按[浏览器联调](../../scripts/integration/verify-plugin-clients.mjs)的方式把外部域名映射到本地替身，阻断其余外连。注明替身内容及大小，保留第三方请求。
3. 开发和生产各测访客、登录两种身份的冷、热访问。每次使用独立浏览器上下文，登录仅预置会话。冷访问禁用 HTTP 缓存，热访问启用缓存，先正常打开首页等数据落盘，离开后再次导航。每组至少三轮，保存脱敏逐请求记录和各指标中位数。
4. 从导航开始全程不交互。逐帧记录搜索框可见、搜索框与顶栏、Pin 区、底栏同时可见的时间。等自动加载、预取和延后请求结束并持续静默至少 2.5 秒，排除热更新长连接。检查时间线，延后任务较晚时延长观察。末次请求完成时间只作诊断。
5. 按浏览器网络记录统计请求数、传输字节与解码字节。静态资源含 HTML、JS、CSS、字体、图标、内置回退图和第三方资源。另列动态壁纸、个人书签树和其余 API，四类相加得到实际总量。生产冷访问分别核对 JS、CSS 的 gzip 正文和静态总传输量（250、30、500 KB，1 KB = 1,000 B）。记录请求和响应编码，无 gzip 时保留原始传输并逐文件估算 gzip，禁止用估算替代实测。
6. 同样条件下分别重新导航，在控件可见后尽早输入并提交网页搜索、检索唯一的预设书签、点击已有 Pin。记录从导航到首次成功提交、结果可见或点击成功的耗时，核对目标 URL 与实际导航。访客的个人检索和 Pin 标为不适用。比较前后中位数时同时检查样本波动、缓存命中和主机负载。
