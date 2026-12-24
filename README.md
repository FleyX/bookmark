# 签签世界

[在线体验](https://bm.148481.xyz) · [English](README.en.md) · [自托管](DEPLOY.md) · [使用指南](HELP.md) · [更新日志](CHANGELOG.md)

把散落在不同浏览器里的书签放到同一棵目录树里。在任意设备上登录网页版，就能按标题、网址或目录查找收藏。忘了完整标题？输入拼音首字母 `zn` 也能找到“城市漫步指南”。

![在书签管理中输入 zn，找到两条包含“指南”的书签](docs/images/search.png)

- 从 Chrome、Edge、Firefox 导入书签 HTML，也支持 OneEnv 备份。随时导出 HTML 带走书签。
- 拖动整理多级目录，把常用链接固定到首页，选择自己习惯的网页搜索引擎。
- 在 Chrome 里右键收藏、打开书签侧栏，或只同步选定的目录。

## 快速启动

一个 Go 进程提供网页、API、上传文件、插件包和图标服务。唯一外部依赖是 PostgreSQL 16 及以上，默认部署 18。也可[直接运行独立程序](DEPLOY.md#独立程序)。

**已有 1.x 站点？** 请暂停自动更新，先阅读[从 1.x 升级到 2.0.0](docs/deployment/upgrade-from-1x.md)。不要直接拉取 `latest` 或替换旧站镜像。已使用 2.x 请看[常规升级](docs/deployment/upgrade.md)。

新装请先在 [Releases](https://github.com/FleyX/bookmark/releases) 确认已有 Go 正式版。开发分支沿用上一版版本号，试用请按[本地开发](docs/development/README.md)构建。在 Linux AMD64 或 ARM64 上准备 Docker 和 Compose v2，将所选正式标签的 docker-compose.yml 下载到独立空目录。按[部署指南](DEPLOY.md)限制文件权限、固定同版镜像，填写 JWT 密钥、管理员初始密码和 PostgreSQL 密码，将 `BOOKMARK_HOST` 设为浏览器实际访问地址。然后在部署目录执行

```sh
docker compose up -d --wait
```

打开[本机登录页](http://localhost:8080/public/login)，用 `admin` 和初始密码登录。在个人中心改密后清空文件顶部的 `admin-password`，再次执行启动命令。

## 安装 Chrome 插件

在**自己登录的站点**打开「关于」（/public/about），下载配套 ZIP 并解压。在 `chrome://extensions` 打开开发者模式，点击「加载已解压的扩展程序」，选择包含 `manifest.json` 的目录。点击插件图标登录。[首次同步前请阅读覆盖提示](HELP.md#书签双向同步)。

## 参与项目

[贡献指南](CONTRIBUTING.md) · [本地开发](docs/development/README.md) · [正式发布](docs/deployment/release.md) · [问题反馈](https://github.com/FleyX/bookmark/issues) · [私下报告安全问题](SECURITY.md) · [MIT 许可证](LICENSE)
