# 部署签签世界

[迁移、备份和回退](docs/deployment/upgrade.md) · [日常使用](HELP.md) · [开发构建](docs/development/README.md)

**已有 MySQL 站点不要执行首次安装。** 目标空库一旦启动普通应用就不能用于跨库导入。先读[停机迁移步骤](docs/deployment/upgrade.md)。本文适用于 Go 版，请在 [Releases](https://github.com/FleyX/bookmark/releases) 确认正式镜像已发布。开发树沿用上次正式版版本号，不能据此推断同名镜像使用 Go。

## 首次安装

Linux AMD64 或 ARM64 主机安装 Docker 和支持 `up --wait` 的 Compose v2。用独立空目录下载同一正式标签的模板。所有 Compose 命令都在部署目录执行，勿在源码根目录运行。

```bash
umask 077
mkdir bookmark-site && cd bookmark-site
read -rp 'Go 正式标签 vX.Y.Z ' tag
curl -fsSLO "https://raw.githubusercontent.com/FleyX/bookmark/$tag/docker-compose.yml"
chmod 600 docker-compose.yml
```

编辑副本。将 app.image 的 latest 换为所选版本号（去掉 v），例如完成发布核验后使用 `ghcr.io/fleyx/bookmark:2.0.0`。另一仓库为 `registry.cn-hangzhou.aliyuncs.com/az3/bookmark`，两个仓库同版应有相同双架构索引摘要。按正式发布记录核对，也可用仓库名加 `@sha256:…` 固定摘要。不要用浮动标签跨库升级。

在顶部保留 & 和 * 引用，填写三项相互独立的值。密码中的美元符号写成双美元符号。文件含明文凭据，限制读取权限，不要提交或分享展开后的配置。

| 项目 | 用途 | 可选生成命令 |
|---|---|---|
| jwt-secret | 会话签名，重建时保持一致 | `openssl rand -hex 32` |
| admin-password | 空库创建 admin，6–18 位英文字母、数字或下划线 | `openssl rand -hex 9` |
| postgres-password | 数据库密码，内置初始化用户拥有数据库管理权限 | `openssl rand -hex 32` |

设置 `BOOKMARK_HOST` 为浏览器实际访问的 HTTP(S) 地址，含非默认端口，无子路径。默认端口映射为 8080，对外使用 HTTPS。主机反代可改为 `127.0.0.1:8080:8080`，转发整个站点，包含 API、静态资源、上传、插件契约页面和刷新请求，允许 10 MiB 上传。不要公开数据库端口。仅运行一个 app 实例。

```bash
docker compose config --quiet
docker compose pull
docker compose up -d --wait --wait-timeout 180
docker compose ps
```

默认只有 Go 应用和 PostgreSQL 18。数据库挂载 `./storage/postgres` 到 `/var/lib/postgresql`，上传挂载 `./storage/uploads` 到 `/opt/files`，均需可写并持续备份。新密码只在空库初始化时生效，已有数据库改密须先在数据库内轮换并同步更新应用配置。

## 外置 PostgreSQL

预建专用空库，使用 PostgreSQL 16 或更高版本。16、17、18 已验证。账号需能连接、在 public 建表及升级本站对象。删除整个 postgres 服务和 app 的 depends_on。保留 PGPASSWORD 对顶部密码的引用，修改 app 环境中的连接串，例如

```yaml
BOOKMARK_DATABASE_URL: postgres://bookmark@db.example.org:5432/bookmark?sslmode=verify-full
```

使用可信证书，私有 CA 可只读挂载并在 URL 追加 `&sslrootcert=/证书路径`。模板禁用 TLS 的例子仅限隔离网络。应用重建前确认外置库可达。新站执行上方启动命令，旧站先迁移。

## 独立程序

从已核验的正式标签按[构建步骤](docs/development/backend.md#构建和启动)生成集成程序，将单个程序复制到运行主机。运行时只需 PostgreSQL、系统根证书及可写的上传和临时目录。通过服务管理器的受保护配置提供以下环境变量，密钥和密码要求同上。

- `BOOKMARK_LISTEN=127.0.0.1:8080`、`BOOKMARK_HOST=https://bookmarks.example.org`、`BOOKMARK_FILE_SAVE_PATH=/srv/bookmark/uploads`。
- `BOOKMARK_DATABASE_URL`、`PGPASSWORD`、`JWT_SECRET`、首次安装用的 `INITIAL_ADMIN_PASSWORD`。

执行 `./bookmark`，用 SIGTERM 正常停服。网页、API、公开文件、插件包、图标获取和后台任务均由此进程提供。无需运行时安装 Node.js、Nginx、Redis 或独立图标服务。

## 上线检查与常见问题

- 打开[本机登录页](http://localhost:8080/public/login)或自己的站点。新站用 admin 登录并修改密码及邮箱。验证新密码后清空 admin-password，重新执行启动命令应用配置。已有账号时不会覆盖账号或授予权限。
- 检查 `/static/version.json` 的网页版和插件版本，以及 `/bookmark/api/common/config/global` 返回 code 1 且 data.map.pluginVersion 一致。刷新关于页并从本站下载插件，核对 ZIP 站点地址。修改公开地址后重建 app 并重新下载。
- 仅 `files/public` 下普通文件可经 `/files/public/` 下载，检查头像与图标、目录层级和文件权限，不使用符号链接。不要直接公开上传根目录。
- 邮件、GitHub 登录、代理、每日背景和图标策略见[配置说明](docs/development/backend.md#账号与会话配置)。默认禁止抓取内网图标，非可信站点不要开启 BOOKMARK_ICON_ALLOW_PRIVATE。
- 未就绪可查看 `docker compose logs --tail 80 app`，核对连接、权限和数据库版本。若提示迁移未完成，立即按[恢复说明](docs/deployment/upgrade.md#失败与回退)处理。
