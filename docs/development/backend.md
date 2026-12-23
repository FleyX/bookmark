# Go 后端本地开发与验证

[本地启动](README.md#启动开发环境)只需 PostgreSQL 16+ 作为数据库。仅[存量站点预检和迁移](../deployment/upgrade.md)连接 MySQL。开发构建沿用上次正式版的版本号，不能用于存量站点切换。

## 业务模块与分层检查

按[模块分层决策](../adr/0015-go-module-layering.md)选择规则的归属。本页源码路径相对 `backend/`，下表相对 `internal/`，命令在仓库根目录执行。

| 模块 | 职责 |
| --- | --- |
| `accounts` | 身份、会话、个人资料、用户管理与账号生命周期 |
| `preferences`、`feedback` | 分别管理个人搜索引擎等偏好、接收用户反馈 |
| `bookmarks` | 个人书签树、版本、检索、导入导出、Pin、访问计数及书签运维 |
| `sync` | 同步目录对、节点映射、首次对齐、增量同步与操作回执 |
| `site` | 网页、公开文件、站点配置、本站插件包、背景与活动记录 |
| `siteicons` | 网站图标获取、缓存、默认图标和后台队列 |
| `migration` | 独立的存量站点预检与转换，普通启动不调用 |

业务包按需分层，依赖方向见[后端规范](../../backend/AGENTS.md)。[应用入口](../../backend/cmd/bookmark/)负责注入连接池、事务、网络与文件能力。`api` 是公共 HTTP 入口和书签 Handler，账号等模块在各自的 `handler` 处理请求。`site` 和 `siteicons` 根包按 Service 检查，`remote` 适配器隔离外部网络。

### 共享事务

[书签与同步](../adr/0016-bookmark-sync-boundary.md)通过[入口注入的事务](../../backend/cmd/bookmark/wiring/bookmarks.go)协作。`WithOwner` 先锁账号行，串行化同一账号的写入。回调失败则整体回滚，绑定的操作不能逃出回调。整树快照使用只读、可重复读事务。

- 移动目录时，位置、子树路径、移出范围的映射清理和书签版本一起提交。移动配对根保留配对身份。
- 应用同步时，先检查已接受的操作，再校验修订号。树、映射和回执一起提交。仅补齐映射时，更新 `revision`，保留 `appRevision` 和网页书签版本。
- `/apply` 每次最多接收 10,000 个节点，目录和链接均计数，配对根不计数。必须提交整个配对子树，分批提交会删除未出现在当前批次中的节点。

### 契约、错误与测试

按[HTTP 契约决策](../adr/0017-api-contract-models.md)，Handler 使用独立请求与响应 DTO，保留字段顺序、时间字符串、缺失值和显式 null 的差异。例如编辑书签时省略 URL 默认为空字符串，显式 null 保留原 URL。同步树的空目录返回 `[]`，叶节点返回 `null`。领域与持久化模型仅在含义一致且无数据库依赖时共用。

Repository 返回持久化错误，业务层将已知失败转换成 `apperr.Invalid`、`apperr.Rule`、`apperr.Unauthenticated` 或 `apperr.Forbidden`。HTTP 入口分别映射为 -2、0、-1、-3 并保留原提示，成功为 1。系统故障保留原因供服务端记录，客户端只收到 0 和「服务器异常」。

[架构检查](../../backend/architecture_test.go)随 Go 单测执行。按文件、行列和规则排查跨模块依赖及越层访问，调整规则时补充允许和拒绝示例。数据库、浏览器和接口契约测试需[按改动范围单独执行](README.md#按改动范围验证)。

## 构建和启动

从仓库根目录执行。两种构建都嵌入[版本文件](../../backend/version.json)及 SQL，运行时无需源码或 Node.js。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
(cd frontend && pnpm install --frozen-lockfile)
bash scripts/build/build-go-site.sh
# 只开发 API 时，可省去以上两步，使用纯 Go 构建
# go build -C backend -o "$TMPDIR/bookmark" ./cmd/bookmark
```

集成构建包含网页和插件。将 `BOOKMARK_HOST` 设置为浏览器实际访问的 HTTP(S) 站点地址，含非默认端口，不含子路径、通配符、凭据、查询参数或片段。使用反向代理时也填写对外地址，修改后重启。数据库、监听地址及目录配置见[部署指南](../../DEPLOY.md)。

## 账号与会话配置

- 普通启动需要非空的 `JWT_SECRET`。同一站点重启应沿用密钥。首次启动无用户时，需要设置 `INITIAL_ADMIN_PASSWORD`，由 6 到 18 位字母、数字或下划线组成，创建的用户名为 `admin`，邮箱为 `admin@example.com`。登录后请修改密码和邮箱。已有账号时不会覆盖密码或授予管理员权限，初始化后可清空该变量。
- GitHub 登录使用 `GITHUB_CLIENT_ID` 和 `GITHUB_SECRET`。网页回调路径为 `/public/oauth/github`。如需出站 HTTP 代理，同时设置 `PROXY_IP`（主机名或 IP，不带协议）和 `PROXY_PORT`（1 至 65535）。换取令牌和获取用户资料均通过该代理，连接失败时不会回退直连。两项均非空但端口无效时拒绝启动。任一项为空时沿用 Go 默认 HTTP 传输行为。全局配置仅公开 GitHub 客户端 ID 和显式代理是否启用（`proxyExist`），不返回密钥、代理地址或端口。
- 找回密码与换邮箱使用 `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME` 和 `SMTP_PASSWORD`。用户名兼作发件邮箱。默认 465 端口使用隐式 TLS，其他端口要求 STARTTLS。换邮箱还需设置包含协议及非默认端口的公开站点地址 `BOOKMARK_HOST`，确认页为 `/public/verifyEmail?key=…`。未配置邮件时不会启用固定验证码。
- `jwt-token` 的 `userId` 为字符串，`exp` 为秒级时间戳。插件会话继承网页会话的到期时间，可独立退出。重置密码撤销全部会话，个人中心正常改密保留原会话。
- `GET /user/currentUserInfo` 的 `password` 固定返回空串，通过 `noPassword` 判断是否设置密码。

## 个人中心和站点配置

- `BOOKMARK_FILE_SAVE_PATH` 指向上传目录，默认使用工作目录下的 `storage/uploads`。沿用旧站数据时保留 `files/public` 这一层，集成镜像中的对应目录为 `/opt/files/files/public`。Go 仅公开 `/files/public/` 下的普通文件，不提供目录列表。个人头像限制为 200 KiB。
- `BOOKMARK_BING_HOST` 未设置时使用 `https://cn.bing.com`，设为空字符串可关闭下载，继续使用已有背景。下载失败保留上次的 `/files/public/bing.jpg`。
- 网站图标默认拒绝内网和特殊用途地址。只有信任全部用户及其书签目标时才设置 `BOOKMARK_ICON_ALLOW_PRIVATE=true` 并重启服务。开启后用户可以触发向内网的请求。图标获取不使用出站代理，失败时保留默认网站图标。

## 数据库生命周期

- [PostgreSQL 迁移](../../backend/internal/postgres/migrations/)独立编号，与 MySQL Flyway V33 分开维护。只追加连续的 `V数字__中文描述.sql`，每个版本一个文件，使用可在事务内执行的 PostgreSQL 16 语法。启动先核对主版本下限，再用事务级咨询锁串行化初始化。未提交前不监听 HTTP。
- 仅空库可创建新站。已有站点读取 `public.site_state` 的唯一记录，按 `schema_version` 补齐迁移。DDL、版本推进与结构校验在同一事务中完成。失败时检查日志、连接权限和备份，修复原因后重启。不要删除版本记录或手工跳过迁移。
- 独立迁移命令先单独提交 V1 和 `status='importing'`，再在一个事务内完成余下建表、数据转换和校验，最终才改为 `ready`。普通启动对未完成迁移、状态缺失的非空库和高于当前程序的结构版本一律拒绝。不要先用普通服务启动待导入的空库。
