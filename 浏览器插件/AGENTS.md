# AGENTS.md — 浏览器插件 bookmarkBrowserPlugin

Chrome 扩展（Manifest V3），**原生 JS，无 npm、无构建工具、无模块化**。改动后无需编译；部署时根目录 `build.sh` 会把本目录整体打成 zip 放到 `bookmark_front/public/static/bookmarkBrowserPlugin.zip`。

## 结构

| 文件 | 职责 |
|---|---|
| `manifest.json` | MV3 清单，permissions：`activeTab`、`contextMenus`、`storage`；host permission 仅签签世界站点 |
| `background.js` | service worker：右键菜单、收藏草稿、token 存取（`chrome.storage.local`）和登录完成通知 |
| `popup/` | 点击图标的弹窗页 |
| `bookmark/` | 独立右键收藏窗口：读取目录、选择目录并保存 |
| `options/` | 设置页（当前为空壳占位） |
| `tab/` | 新标签页，meta refresh 直接跳转 https://bm.fleyx.com |
| `static/js/` | `config.js`（站点地址配置）、`content.js`（签签世界登录桥）、未引用的历史第三方库（axios.min.js、jquery.js） |

## 风格约定（与存量保持一致，不要"顺手现代化"）

- `var` + `function` 声明与 `async/await`、箭头函数、模板字符串混用是现状，**保持所在文件既有风格**，不全局改写。
- 无 import/export：HTML 中按顺序加载所需全局脚本（例如先 `config.js` 再 `content.js`）。
- 缩进 2 空格，K&R 花括号。
- 不接入前端那套 ESLint/Prettier。

## 消息通信约定

扩展内部（background / content / popup / bookmark）与页面之间统一信封：

```js
{ code: "事件名", data: 任意, receiver: "background" | "content" | "popup" | "bookmark" | "page" }
```

- 通道：`chrome.runtime.sendMessage` / `chrome.tabs.sendMessage` / `window.postMessage`（页面 ↔ content），无长连接。
- 现行事件：`setToken` / `setTokenOk` / `getToken` / `clearToken`、`bookmarkLoginCompleted`。旧版插件的站点契约消息仍保留在页面侧，新增事件沿用同一信封。
- `bookmarkLoginCompleted` 不含 token，只携带登录标签 ID；收藏窗口仅接受本扩展后台发送且与本次收藏登录标签匹配的通知。

## 与后端的交互

- 全局配置在 `static/js/config.js`：仅保留 `bookmarkHost`、`bookmarkOrigin`，不为 axios 设置默认值。收藏窗口通过 `jwt-token` 请求头调用书签接口。
- 弹窗从 `manifest.json` 读取已安装版本，并通过无认证 `GET /bookmark/api/common/config/global` 查询服务端公布版本；版本请求不携带登录令牌。
- token 只存 `chrome.storage.local`，由 background 作为会话权威；JWT 有效性使用 background 的 `checkTokenValid`，不要在其他文件复制判断。
- 登录流程：打开签签世界 `/manage/sso/auth`，token 经 `window.postMessage` → content → background 校验并存储；background 再按登录标签 ID 通知对应的收藏窗口恢复。
- 新增书签：右键菜单先校验当前页并写 `chrome.storage.session` 草稿，再打开 `bookmark/` 独立窗口；窗口通过已有书签 API 读取目录并保存。

## 注意

- `bookmarkHost` 硬编码为 `https://bm.fleyx.com`，本地调试需手动改，**不要提交改后的值**。
- 修改 `manifest.json` 的 permissions/结构会影响已安装用户，变更需在提交说明中写明。
