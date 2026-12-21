# 用 Docker Compose 部署签签世界

[已有站点迁移、备份与回滚](docs/upgrade.md) · [日常使用和插件](HELP.md) · [项目主页](README.md)

本文适用于集成镜像。**首个集成镜像尚待正式发布**，请以 [GitHub Releases](https://github.com/FleyX/bookmark/releases) 中明确提供镜像的版本为准。仓库中的开发版本号不能用于判断镜像是否已发布。

## 首次安装

准备 Linux AMD64 或 ARM64 主机、Docker 和支持 `up --wait` 的 Compose v2 或更新版本。部署机无需 Java、Node 或源码。使用独立空目录，避免混用旧项目的配置和数据。以下命令使用 Bash、curl 和 OpenSSL。

在 Releases 选定版本，输入完整 Git 标签（含 `v`）。从该标签下载两个文件，并把应用固定到相同版本。也可在标签页手动保存 [docker-compose.yml](docker-compose.yml) 和 [.env.example](.env.example)。

```bash
mkdir bookmark-site && cd bookmark-site
read -rp '正式标签 vX.Y.Z: ' tag
base="https://raw.githubusercontent.com/FleyX/bookmark/$tag"
curl -fsSLO "$base/docker-compose.yml"
curl -fsSLO "$base/.env.example"
umask 077
sed "s/^BOOKMARK_VERSION=.*/BOOKMARK_VERSION=${tag#v}/" .env.example > .env
chmod 600 .env
```

确认两次下载均成功。编辑这个部署目录里的 `.env`，不要在源码目录中操作。每个密钥单独生成，妥善保存。配置文件、备份和展开后的 Compose 配置都可能含有凭据，切勿公开。

| 必填项 | 用途 | 生成方式 |
| --- | --- | --- |
| `JWT_SECRET` | 会话签名，轮换后需重新登录 | `openssl rand -hex 32` |
| `MYSQL_ROOT_PASSWORD` | 新建 MySQL 的管理密码 | `openssl rand -hex 32` |
| `MYSQL_PASSWORD` | 应用数据库账号的密码 | `openssl rand -hex 32` |
| `INITIAL_ADMIN_PASSWORD` | 仅用户表为空时需要，6–18 位英文字母、数字或下划线 | `openssl rand -hex 9` |

若从其他设备访问，启动前先设好下面的站点地址和访问控制。默认端口映射会监听宿主机所有接口。

```bash
docker compose config --quiet
docker compose config --images
docker compose pull
docker compose up -d --wait --wait-timeout 240
docker compose ps
```

等 `app` 健康后打开 [本机登录页](http://localhost:8080/public/login) 或自己的站点。使用 `admin` 和刚填的初始密码登录。进入「个人中心」，点击密码一栏修改密码，验证新密码可登录。清空 `INITIAL_ADMIN_PASSWORD` 后再次运行 `docker compose up -d --wait`。已有账号不会因此重置。没有 SMTP 时，可从「管理后台 → 用户管理」为其他人创建账号。

## 选择镜像和端口

`BOOKMARK_IMAGE` 只填仓库名，`BOOKMARK_VERSION` 填去掉 `v` 的三段式正式版本号，或填 `latest` 跟随最新稳定版。默认使用 GitHub Container Registry（GHCR），也可选阿里云。已有部署如果在 `.env` 中指定了旧仓库，请同步修改 `BOOKMARK_IMAGE`。

```dotenv
BOOKMARK_IMAGE=ghcr.io/fleyx/bookmark
BOOKMARK_VERSION=latest
```

```dotenv
BOOKMARK_IMAGE=registry.cn-hangzhou.aliyuncs.com/az3/bookmark
BOOKMARK_VERSION=latest
```

两个架构共用同一标签。运行 `docker compose config --images` 应看到所选仓库和标签，以及 MySQL、Redis 和 IconServer。生产环境建议固定版本，更新前先看[升级指南](docs/upgrade.md)。`latest` 不会自动替换运行中的容器。

默认只发布 `app` 的一个端口。容器内 Nginx 提供网页、前端路由、`/static/` 和 `/files/public/`，并将 `/bookmark/api` 转发给只监听容器回环地址的 Java 服务。其余三个服务走 Compose 内网。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `BOOKMARK_HOST_PORT` | `8080` | 宿主机端口，冲突时改这里 |
| `BOOKMARK_PORT` | `8080` | 容器内 Nginx 端口，Compose 同步调整映射 |
| `BOOKMARK_HOST` | `http://localhost:宿主机端口` | 浏览器实际使用的 HTTP(S) 源地址，含非默认端口，不含路径、参数或凭据 |

例如让外层反向代理终止 HTTPS，将整个站点转发至宿主机的 `18080`，保留 Host 并限制直连端口。若代理在同一宿主机，可将 Compose 的端口映射改成 `"127.0.0.1:18080:9080"`。不要对版本文件和插件包做长期缓存。

```dotenv
BOOKMARK_HOST=https://marks.example.org
BOOKMARK_HOST_PORT=18080
BOOKMARK_PORT=9080
```

## 数据与可选服务

相对路径以 Compose 文件所在目录为基准。不要把真实密钥写进示例文件。修改配置后执行 `docker compose up -d --wait` 让容器读取新值。

| 变量 | 默认值和用法 |
| --- | --- |
| `MYSQL_DATA_PATH` | `./storage/mysql`，账号、书签、设置和迁移历史。空目录初始化后，改环境变量不会修改库内密码 |
| `MYSQL_ADDRESS`、`MYSQL_USERNAME` | `mysql:3306`、`bookmark`。库名固定为 `bookmark`，新库使用 MySQL 8.0、utf8mb4 和 `lower_case_table_names=1` |
| `BOOKMARK_FILE_SAVE_PATH` | `./storage/uploads` 挂到 `/opt/files`，应包含 `files/public/`，保存头像等文件。只有公开子目录经 Nginx 提供下载 |
| `REDIS_DATA_PATH` | `./storage/redis`，保留 Redis 持久化数据，包括队列和会话相关状态 |
| `REDIS_HOST`、`REDIS_PORT`、`REDIS_DATABASE`、`REDIS_PASSWORD` | 默认 `redis`、`6379`、`0` 和空密码。可设置独立随机密码，不要对公网发布 Redis |
| `ICONSERVER_URL` | 默认 `http://iconserver:8080`，由后端访问，获取网站图标 |
| `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD` | 邮件验证码、注册和找回密码，默认端口 `465`，需匹配服务商的 SSL 配置 |
| `PROXY_IP`、`PROXY_PORT` | 后端出站 HTTP 代理，按需成对填写 |
| `GITHUB_CLIENT_ID`、`GITHUB_SECRET` | GitHub OAuth，回调为站点地址加 `/public/oauth/github`，仅客户端 ID 向网页公开 |

改用外部服务时，地址应从应用容器可达。为应用账号授予 `bookmark` 库所需的读写和迁移权限。同步调整 Compose 中对应服务与 `app.depends_on`，否则仍会初始化并等待内置服务。

## 上线检查与常见问题

在浏览器打开首页、`/manage/bookmarkTree` 和 `/public/about`。登录、新建书签并刷新，检查头像等公开文件。用实际站点地址替换下方地址。

```bash
site=http://localhost:8080
curl -fsS "$site/static/version.json"
curl -fsS "$site/bookmark/api/common/config/global"
curl -fsS "$site/static/bookmarkBrowserPlugin.zip" -o plugin.zip
unzip -p plugin.zip manifest.json
unzip -p plugin.zip static/js/config.js
```

检查静态文件的 `appVersion` 与正式标签一致（去掉 `v`），`pluginVersion` 与旧版插件接口的 `data.map.pluginVersion`、包内 `version` 一致。全局配置的 `code` 应为 `1`。插件的站点地址、主机权限和登录脚本匹配范围应指向本站。[安装后](HELP.md#chrome-插件)试一次登录和右键收藏。

- **页面打开但无法登录？** 查看 `docker compose ps` 和 `docker compose logs --tail 80 app mysql redis`。检查端口、初始密码、数据库权限和 Redis 密码。发现迁移错误先[停止升级](docs/upgrade.md#失败与回滚)。
- **公开文件 404 或 403？** 核对挂载层级、目录遍历和文件读取权限。Nginx 的 `www-data` 需能读取公开文件，公开目录内禁用符号链接。不要开放整个上传目录。
- **插件跳错站？** 核对 `BOOKMARK_HOST` 的协议、域名和端口。重新执行 `up -d`，从本站重新下载并加载。单独 `restart` 不会应用变更的环境变量。
- **网页提示有新版，插件却没提示？** 自托管生产站点的「关于本站」会从浏览器向官网查询网页版版本，查询失败时可能没有提示。插件只检查本站静态版本，两者独立定版。提示不会自动升级服务或插件。
