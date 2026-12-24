# AGENTS.md — 浏览器插件

使用 Chrome Manifest V3 和原生 JavaScript，无需编译。沿用现有文件风格、两空格缩进和 K&R 花括号。按顺序加载全局脚本，勿引入前端工具链或模块化改造。

## 会话与权限

- 令牌只存 `chrome.storage.local`，由 background 统一维护和验证。插件退出不影响网页会话。
- 登录桥只接收本站顶层 `/manage/sso/auth` 的消息。校验来源、标签与目标，禁止在日志和登录完成通知中携带令牌。
- 消息沿用 `{ code, data, receiver }`。收藏窗口只接受本扩展后台发送且与登录标签匹配的完成通知。
- 保持最小权限，书签权限按需申请。修改 manifest 权限或结构时在提交说明中写明影响。
- 修改同步时验证首次对齐、增量应用、重试和解绑。不得用真实浏览器资料或真实账号演练。

## 打包与验证

- 调试用打包参数或 `BOOKMARK_PLUGIN_ORIGIN` 指定站点。不要修改源码默认地址或提前改版。
- 新增顶层运行资源需更新 [打包清单](scripts/package-plugin.mjs)。源码规范、开发脚本及测试文件不得进入 ZIP。
- 从仓库根目录执行以下命令。涉及客户端交互时按[插件指南](../docs/development/extension.md)联调本站当前下载包。

```bash
bash extension/scripts/package-plugin.sh "$TMPDIR/plugin.zip" http://127.0.0.1:4531
```
