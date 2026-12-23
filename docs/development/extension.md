# 插件开发

按[本地开发](README.md#插件和集成验证)生成并解压 ZIP。使用独立 Chrome 配置，在扩展管理页打开开发者模式，加载解压目录。核对站点地址和版本后使用测试账号登录。

## 运行流程

- [打包脚本](../../extension/scripts/package-plugin.mjs)按清单复制运行文件，将 [版本文件](../../backend/version.json) 的 pluginVersion 写入临时 manifest，并配置站点权限、登录脚本匹配范围和站点地址。集成程序启动时再按 BOOKMARK_HOST 生成本站 ZIP。
- `popup/` 从运行中的 manifest 读取已安装版本，从本站 `/static/version.json` 查询可下载版本。版本请求不带令牌。
- 网页在 `/manage/sso/auth` 创建独立会话，[content 脚本](../../extension/static/js/content.js)与 [background](../../extension/background.js)通过 setToken 和 setTokenOk 完成登录。
- 右键收藏把草稿暂存到 chrome.storage.session，打开 `bookmark/` 独立窗口。需要重新登录时，后台按登录标签 ID 发送 bookmarkLoginCompleted，窗口恢复草稿。
- `side-panel/` 浏览并检索书签。`options/` 选择同步范围并预览首次同步。同步影响范围见[同步决策](../adr/0004-bookmark-sync-initial-reconciliation.md)。

## 联调

从仓库根目录执行以下命令，使用 Chrome for Testing 验证当前服务提供的插件。自动化覆盖登录、收藏、刷新、侧栏和同步。原生菜单展示及首次授权提示需手动核对。

```bash
bash scripts/build/build-go-site.sh
bash scripts/integration/verify-go-site.sh binary "$TMPDIR/bookmark" --clients
```
