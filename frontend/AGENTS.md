# AGENTS.md — Vue 前端

沿用 Vue 3 Options API、ant-design-vue 4、Pinia、Vue Router、Less、Vite 和 pnpm。使用 JavaScript，避免引入 Composition API、`<script setup>` 或 TypeScript。

## 页面与组件

- 页面放在 `src/views/`，目录用 lowerCamel，入口用 `index.vue`。页面私有组件就近维护，共用组件放 `src/components/`，布局放 `src/layout/`。
- 组件名用 PascalCase，组件文件用 PascalCase.vue，工具用 XxxUtil.js，store 模块与 CSS 类名用 lowerCamel。
- 使用 template、script、scoped Less，尺寸用 rem，全局变量从 `src/assets/global.less` 引用。导入用 `@/` 别名。
- 路由集中在 `src/router/index.js`，页面懒加载。管理入口按 isAdmin 展示，接口权限由后端实时判定。
- 插件登录依赖 `/manage/sso/auth`。修改路由、消息、登录或同步时验证当前插件和网页。

## 请求与状态

- 组件通过 `HttpUtil` 请求 API，禁止直接调用 axios。成功结果已解包，勿再次读取 data 或重复处理业务码。
- Pinia 使用选项式 store。组件外显式传入 pinia 实例。初始化、切换账号与退出由 `src/store/index.js` 统一编排。
- 写入 localforage 前将响应式对象深拷贝为可存储数据。异步写入和跨标签页通知必须核对账号与会话。
- OAuth 密钥只交给后端。版本来自 [backend/version.json](../backend/version.json)，禁止另存一份发布版本。

## 验证

在 frontend 执行 `pnpm build` 和 `pnpm lint`，两项均须通过。保持现有 ESLint 与 Prettier 配置，勿顺手格式化无关文件。缓存、检索及浏览器联调见[前端开发指南](../docs/development/frontend.md)。
