# 用 Docker Compose 部署签签世界

[已有站点迁移、备份与回滚](docs/upgrade.md) · [日常使用和插件](HELP.md) · [项目主页](README.md)

本文适用于 1.x Java 集成镜像。开发分支的根目录模板用于 [Go 集成站点](docs/go-development.md#go-集成镜像和-compose)，本地 Java 对照使用 [Java 模板](deploy/docker-compose.java.yml)。**首个集成镜像尚待正式发布**，请以 [GitHub Releases](https://github.com/FleyX/bookmark/releases) 中明确提供镜像的版本为准。仓库中的开发版本号不能用于判断镜像是否已发布。

## 首次安装

准备 Linux AMD64 或 ARM64 主机、Docker 和支持 `up --wait` 的 Compose v2 或更新版本。只需下载一个文件。选定正式标签（含 `v`）后，在 Bash 中执行以下命令，也可以手动下载该标签的 [docker-compose.yml](https://github.com/FleyX/bookmark/blob/v1.6.0/docker-compose.yml)。

```bash
mkdir bookmark-site && cd bookmark-site
umask 077
read -rp '正式标签 vX.Y.Z: ' tag
curl -fsSLO "https://raw.githubusercontent.com/FleyX/bookmark/$tag/docker-compose.yml"
chmod 600 docker-compose.yml
```

编辑独立部署目录中的 `docker-compose.yml`。在顶部 `x-config` 中填写四项，只修改引号里的内容，保留 `&` 和 `*` 引用。每项单独生成一次，外置数据库则填写已有密码。密码中的 `$` 在 Compose 文件里写成 `$$`。**文件包含明文凭据，不要提交、公开或粘贴展开后的配置。**

| 配置 | 用途 | 可选生成命令 |
| --- | --- | --- |
| `jwt-secret` | 会话签名密钥，更换后需重新登录 | `openssl rand -hex 32` |
| `admin-password` | 空库初始化账号 `admin`，6–18 位英文字母、数字或下划线 | `openssl rand -hex 9` |
| `mysql-password` | 内置 MySQL 的 root 和 bookmark 账号共用，外置时仅用于应用账号 | `openssl rand -hex 32` |
| `redis-password` | Redis 连接密码，内置和外置都要填写 | `openssl rand -hex 32` |

内置 MySQL 的应用密码泄露也会暴露 root 密码。默认只有应用的 8080 端口对外开放。若需远程访问、修改端口或使用外部服务，请先完成下方相应配置。

```bash
docker compose up -d --wait --wait-timeout 240
```

打开[本机登录页](http://localhost:8080/public/login) 或自己的站点。使用 `admin` 和初始密码登录，进入「个人中心」修改密码。验证新密码后，将顶部的 `admin-password` 恢复为 `""`，再次执行启动命令。已有账号不会被重置。未配置 SMTP 时，可从「管理后台 → 用户管理」创建账号。

## 镜像和访问地址

默认 `app.image` 为 `ghcr.io/fleyx/bookmark:latest`。生产环境建议将 `latest` 替换为下载时所选的正式版本号（去掉 `v`）。使用阿里云时改为 `registry.cn-hangzhou.aliyuncs.com/az3/bookmark:版本号`。两个架构共用同一标签。更新前先看[升级指南](docs/upgrade.md)。

容器内 Nginx 固定监听 8080，Java 仅监听容器回环地址的 8088。修改宿主机端口时只改 `app.ports` 左侧。将 `app.environment.BOOKMARK_HOST` 设为浏览器实际访问的 HTTP(S) 地址，含非默认端口，不含路径、参数或凭据。插件包和邮件链接都使用该地址。

- 局域网直连示例为 `"18080:8080"` 和 `http://192.168.1.10:18080`。
- 同机反向代理可映射 `"127.0.0.1:18080:8080"`，站点地址填 `https://marks.example.org`。将整个站点转发到宿主机的 18080，保留 Host，避免长期缓存版本文件和插件包。

## 数据与外部服务

默认数据保存在部署目录的 `storage/mysql`、`storage/redis` 和 `storage/uploads`。需要自定义路径时修改对应服务的 `volumes` 左侧。上传目录挂载到 `/opt/files`，保留 `files/public/` 层级并确保 Nginx 可读。Redis 保存队列和会话相关状态。

可以只替换其中一个服务，也可以同时替换两个。首次启动前按需修改下列配置，地址必须从应用容器可达，不能用 `localhost` 指代宿主机。

| 外部服务 | 修改 `app.environment` 和顶部密码 | 删除的服务块 |
| --- | --- | --- |
| MySQL | `MYSQL_ADDRESS` 如 `192.168.1.10:3306`、`MYSQL_USERNAME` 和顶部 `mysql-password` | 整个 `services.mysql` |
| Redis | `REDIS_HOST`、`REDIS_PORT`、`REDIS_DATABASE` 和顶部 `redis-password` | 整个 `services.redis` |

外部 MySQL 请预建 `bookmark` 库，给应用账号授予该库的读写和迁移权限。历史迁移指定了库名。内置使用 MySQL 8.0、utf8mb4 和 `lower_case_table_names=1`。已有数据库的密码需先在数据库内修改，编辑文件不会重设密码。外部 Redis 使用支持密码认证的独立实例或专用逻辑库。

## 高级功能

按需将对应配置加入已有的 `app.environment`，不要重复创建 `environment`。修改配置后重新执行启动命令。

```yaml
      # 邮件验证码、注册和找回密码
      SMTP_HOST: smtp.example.org
      SMTP_PORT: 465
      SMTP_USERNAME: mail@example.org
      SMTP_PASSWORD: "替换为邮件密码"

      # 后端出站 HTTP 代理
      PROXY_IP: 192.168.1.10
      PROXY_PORT: 3128

      # GitHub 登录，回调为站点地址加 /public/oauth/github
      GITHUB_CLIENT_ID: "替换为客户端 ID"
      GITHUB_SECRET: "替换为客户端密钥"

      # 使用外部图标服务时可删除 iconserver 服务块
      ICONSERVER_URL: http://iconserver:8080
```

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

- **页面打开但无法登录？** 查看 `docker compose ps` 和 `docker compose logs --tail 80 app`。检查端口、初始密码、数据库权限和 Redis 密码。发现迁移错误先[停止升级](docs/upgrade.md#失败与回滚)。
- **公开文件 404 或 403？** 核对挂载层级、目录遍历和文件读取权限。Nginx 的 `www-data` 需能读取公开文件，公开目录内禁用符号链接。不要开放整个上传目录。
- **插件跳错站？** 核对 `BOOKMARK_HOST` 的协议、域名和端口。重新执行 `up -d`，从本站重新下载并加载。单独 `restart` 不会应用变更的环境变量。
- **网页提示有新版，插件却没提示？** 自托管生产站点的「关于本站」会从浏览器向官网查询网页版版本，查询失败时可能没有提示。插件只检查本站静态版本，两者独立定版。提示不会自动升级服务或插件。
