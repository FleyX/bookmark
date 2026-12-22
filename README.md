# 签签世界

[在线体验](https://bm.fleyx.com) · [English](README.en.md) · [自托管](DEPLOY.md) · [使用指南](HELP.md) · [更新日志](CHANGELOG.md)

把散落在不同浏览器里的书签放到同一棵目录树里。在任意设备上登录网页版，就能按标题、网址或目录查找收藏。忘了完整标题？输入拼音首字母 `zn` 也能找到“城市漫步指南”。

![在书签管理中输入 zn，找到两条包含“指南”的书签](docs/images/search.png)

- 从 Chrome、Edge、Firefox 导入书签 HTML，也支持 OneEnv 备份。随时导出 HTML 带走书签。
- 拖动整理多级目录，把常用链接固定到首页，选择自己习惯的网页搜索引擎。
- 在 Chrome 里右键收藏、打开书签侧栏，或只同步选定的目录。

## 快速启动

> 首个集成镜像尚待正式发布。请先在 [Releases](https://github.com/FleyX/bookmark/releases) 确认目标版本提供集成镜像。已有站点请走[迁移与升级](docs/upgrade.md)。

准备 Linux AMD64 或 ARM64 主机、Docker 和 Compose v2 以上。从正式标签下载 [docker-compose.yml](https://github.com/FleyX/bookmark/blob/v1.6.0/docker-compose.yml) 到独立空目录，执行 `chmod 600 docker-compose.yml`。在文件顶部填写 JWT 密钥、管理员初始密码、MySQL 密码和 Redis 密码。管理员密码限 6–18 位字母、数字或下划线。内置 MySQL 的 root 和应用账号共用密码，请妥善保管文件。

远程访问或修改端口时，将 `BOOKMARK_HOST` 改为浏览器实际访问地址。使用已有 MySQL 或 Redis、切换镜像仓库和固定版本见[部署指南](DEPLOY.md)。

```sh
docker compose up -d --wait
```

打开[本机登录页](http://localhost:8080/public/login)，用 `admin` 和初始密码登录。在个人中心改密后清空文件顶部的 `admin-password`，再次执行启动命令。

## 安装 Chrome 插件

在**自己登录的站点**打开「关于」（/public/about），下载配套 ZIP 并解压。在 `chrome://extensions` 打开开发者模式，点击「加载已解压的扩展程序」，选择包含 `manifest.json` 的目录。点击插件图标登录。[首次同步前请阅读覆盖提示](HELP.md#书签双向同步)。

## 参与项目

[贡献指南](CONTRIBUTING.md) · [本地开发](docs/development.md) · [正式发布](docs/release-workflow.md) · [问题反馈](https://github.com/FleyX/bookmark/issues) · [私下报告安全问题](SECURITY.md) · [MIT 许可证](LICENSE)
