# Go 后端本地开发与 1.6.0 对照

可构建自带网页和插件的独立程序，或仅启动 API 做接口对照。普通启动只需要 PostgreSQL，不加载根目录环境文件，不连接 MySQL、Redis 或外部图标服务。只有手动执行[存量站点预检或迁移](#存量站点迁移预检)时才需要连接 MySQL。请使用独立的空数据库和空闲端口。根目录 Compose 用于 Go 集成站点。本地使用 [start-local.sh](development.md)。需要历史对照的脚本会[按标签构建](development.md#可选的历史对照)。开发构建仍沿用上次正式版的网页版和插件版本，不能用于存量站点切换。

[兼容性与停机迁移演练](compatibility-rehearsal.md)列出了 Java 1.6.0 的逐项接口对照、隔离浏览器与本站下载包验证，以及 PostgreSQL 16、17、18 的迁移和故障恢复记录。

## 业务模块与分层检查

按[模块分层决策](adr/0015-go-module-layering.md)选择规则的归属。以下目录均相对 `internal/`。

| 模块 | 职责 |
| --- | --- |
| `accounts` | 身份、会话、个人资料、用户管理与账号生命周期 |
| `preferences`、`feedback` | 分别管理个人搜索引擎等偏好、接收用户反馈 |
| `bookmarks` | 个人书签树、版本、检索、导入导出、Pin、访问计数及书签运维 |
| `sync` | 同步目录对、节点映射、首次对齐、增量同步与操作回执 |
| `site` | 网页、公开文件、站点配置、本站插件包、背景与活动记录 |
| `siteicons` | 网站图标获取、缓存、默认图标和后台队列 |
| `migration` | 独立的存量站点预检与转换，普通启动不调用 |

新增业务包放在 `internal/<模块>/<层>`，按需建层。层内子包继承相同规则。跨模块只能通过公开业务接口协作，禁止导入其他模块的 Repository 或 Domain。即使包之间能编译，模块间也不能相互依赖。

- **Handler** 解析协议、校验身份与权限、调用 Service 并转换响应，不访问数据库。`api` 是公共 HTTP 入口和书签 Handler，账号等模块在各自的 `handler` 处理请求。公共与管理员路由在 [permissions](../internal/api/api.go) 按方法和路径登记，其余路由默认要求登录。
- **Service** 编排用例，调用本模块 Domain、Repository 和其他模块的公开 Service，控制事务范围，不写 SQL 或处理 HTTP。`site` 和 `siteicons` 根包也按 Service 检查。
- **Domain** 负责业务规则与状态变化，只依赖纯计算包及 `apperr`，不得依赖 HTTP、数据库、文件系统或外部服务。
- **Repository** 负责本模块 SQL、读写与持久化映射，可依赖本模块 Domain 和 `postgres`，参与调用方指定的事务。账号、站点、图标的 `remote` 适配器隔离外部网络，可引用各自的 Domain。

在 [cmd/bookmark](../cmd/bookmark/) 用构造函数显式注入连接池、事务、网络与文件能力。接口由使用方按所需操作定义，禁止全局数据库单例。数据库连接、结构升级与事务机制放在 `postgres`。独立迁移可读写数据库并调用公开 Service 校验历史数据。不要为基础设施补空层或增加通用 CRUD 转发接口。

### 共享事务

按[书签与同步边界](adr/0016-bookmark-sync-boundary.md)，入口用 `postgres.NewTransaction` 将[同一事务](../cmd/bookmark/wiring/bookmarks.go)绑定到两个模块。Service 决定回调范围，`WithOwner` 先锁账号行，串行化同一账号的树写入。回调失败则整体回滚，绑定的操作不能逃出回调。快照通过 `NewTransactionWithOptions` 选择只读、可重复读。

- **目录移动**由书签 Service 校验来源、目标及排序，修改位置和子树路径，再调用同步 Service 绑定的 `PruneMappings` 清理移出范围的映射。移动配对根保留配对身份。映射清理和书签版本推进与树一起提交。书签模块只接收清理函数，无需反向导入同步模块。
- **应用同步**由同步 Service 在锁内先查已接受的操作，相同操作重放原回执。新操作核对修订号，通过书签 `Writer` 修改树，并在同一事务写入映射和回执。拒绝过期提交，仅补齐映射不推进书签版本。禁止提交后再补写回执或清理映射。

### 契约、错误与测试

按[HTTP 契约决策](adr/0017-api-contract-models.md)，Handler 使用独立请求与响应 DTO，保留字段顺序、时间字符串、缺失值和显式 null 的差异。例如编辑书签时省略 URL 默认为空字符串，显式 null 保留原 URL。同步树的空目录返回 `[]`，叶节点返回 `null`。领域与持久化模型仅在含义一致且无数据库依赖时共用。

Repository 返回持久化错误，业务层将已知失败转换成 `apperr.Invalid`、`apperr.Rule`、`apperr.Unauthenticated` 或 `apperr.Forbidden`。HTTP 入口分别映射为 -2、0、-1、-3 并保留原提示，成功为 1。系统故障保留原因供服务端记录，客户端只收到 0 和「服务器异常」。

在根目录运行 `go test -count=1 -run '^TestArchitecture' .` 单独执行[检查和正反例](../architecture_test.go)。全量 `go test -count=1 ./...` 自动包含该检查，另跑 `go vet ./...`。扫描范围为 `internal` 和 `cmd/bookmark` 的 Go 源码，跳过测试文件和 `testdata`。报错给出文件、行列和规则。先核对目录所属层和导入方向，再检查报错处的数据库调用、SQL 或全局变量。遇到模块环，沿跨模块导入查找反向依赖，将协作接口交由入口注入。SQL 字符串、数据库方法和全局句柄按语法识别，动态拼接、间接调用和自定义包装仍需人工检查。调整规则时同时补充允许和拒绝示例，避免给业务包增加豁免。

Domain 离线测试规则，Service 用模拟依赖验证失败和错误转换，Handler 验证协议与权限。并发、重启与回滚用独立数据库检查提交后的状态。默认跳过的集成用例需按[兼容性演练](compatibility-rehearsal.md#复验方法)补跑，包括三版 PostgreSQL、Java 对照和集成二进制的 `--clients` 联调。只用合成数据和隔离站点。

## 构建和启动

在仓库根目录使用 Go 1.25 或更高版本。标准库提供 HTTP、JSON 和资源嵌入，新增的直接依赖 pgx/v5 提供 PostgreSQL 驱动和连接池。两种构建都嵌入[本站版本文件](../bookmark_front/public/static/version.json)及 SQL，运行二进制无需源码、Node.js 或 Java。以下集成构建还需 Node.js 24 或更高版本和 pnpm。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
(cd bookmark_front && pnpm install --frozen-lockfile)
bash scripts/build-go-site.sh
# 只开发 API 或执行手动迁移时，可省去以上两步，使用纯 Go 构建
# go build -o "$TMPDIR/bookmark" ./cmd/bookmark
```

以下 Bash 示例创建一次性的 PostgreSQL 18，密码和禁用 TLS 的设置仅供本机隔离验证。也可直接设置 `BOOKMARK_DATABASE_URL` 指向 PostgreSQL 16 及以上的专用库，账号须有在 public 中建表和升级这些表的权限。

```bash
pg=$(docker run -d --rm --tmpfs /var/lib/postgresql -p 127.0.0.1::5432 \
  -e POSTGRES_DB=bookmark -e POSTGRES_PASSWORD=local-only postgres:18)
until docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres -d bookmark; do sleep 1; done
export BOOKMARK_DATABASE_URL="postgres://postgres:local-only@$(docker port "$pg" 5432/tcp)/bookmark?sslmode=disable"
export BOOKMARK_LISTEN=127.0.0.1:18088 BOOKMARK_HOST=http://127.0.0.1:18088
export BOOKMARK_FILE_SAVE_PATH="$TMPDIR/uploads" BOOKMARK_BING_HOST=""
# 仅用于上述隔离站点。生产环境应单独生成并妥善保存密钥。
export JWT_SECRET=local-test-signing-key INITIAL_ADMIN_PASSWORD=Local_123
"$TMPDIR/bookmark"
```

另开终端运行 `curl -fsS http://127.0.0.1:18088/bookmark/api/common/config/global`，确认 `code` 为 1。按 Ctrl+C 或发送 SIGTERM 停服，在原终端再次运行 `"$TMPDIR/bookmark"` 可复用数据。测试结束后停服并运行 `docker stop "$pg"`，上述临时库随容器销毁。监听地址默认是 `127.0.0.1:18088`，可设为 `127.0.0.1:0` 让系统分配端口，实际地址见日志。

集成构建使用临时副本运行 Vite 和标准插件打包脚本，排除本地调试 ZIP。程序启动时要求 `BOOKMARK_HOST` 为浏览器实际访问的 HTTP(S) 站点地址，含非默认端口，不含子路径、通配符、凭据、查询参数或片段。即使经反向代理访问也固定使用该地址，修改后重启。首页、前端路由、插件契约页面、API、公开文件和默认网站图标共用一个监听端口。程序在内存中生成 `/static/bookmarkBrowserPlugin.zip`，其插件版本与 `/static/version.json` 及 `/bookmark/api/common/config/global` 一致，网页版版本号独立。

## Go 集成镜像和 Compose

安装网页依赖后，在仓库根目录选用目标架构构建本地镜像。Docker Buildx 只接收交叉编译的 Linux 程序，最终镜像包含该程序和 TLS 根证书。入口直接启动 Go，监听容器 8080，上传根目录为 `/opt/files`。

```bash
bash scripts/build-go-site.sh --image amd64     # ARM64 主机将 amd64 换成 arm64
site=$(mktemp -d "$TMPDIR/go-compose.XXXXXXXX")
install -m 600 docker-compose.yml "$site/docker-compose.yml"
echo "$site"
```

仅在此独立目录编辑[模板](../docker-compose.yml)副本，将 app.image 替换为 `bookmark-go:local` 并在同级添加 `pull_policy: never`，分别填写 JWT 密钥、管理员初始密码和 PostgreSQL 密码。配置 `BOOKMARK_HOST` 和空闲端口，本机测试可将端口映射改成 `127.0.0.1:18088:8080`，地址填 `http://127.0.0.1:18088`。需要关闭外部背景请求时在 app 环境中加入 `BOOKMARK_BING_HOST: ""`。在副本目录执行 `docker compose --env-file /dev/null up -d --wait`，再通过上文的全局配置接口确认应用可用。不要在仓库根目录执行 Compose。

- 此副本只启动本地 `bookmark-go:local` 和 PostgreSQL 18。数据库使用 `./storage/postgres` 挂载到 `/var/lib/postgresql`，上传使用 `./storage/uploads`，重建容器保留这两处数据。只用隔离数据或副本。上传目录下的 `files/public` 和内部文件不能使用符号链接。
- 外置 PostgreSQL 16 或更高版本时，预建专用库，移除 app 的 `depends_on` 和整个 `postgres` 服务。修改 `BOOKMARK_DATABASE_URL` 中的用户、主机、端口、库名及 TLS 选项。密码由 `PGPASSWORD` 引用顶部的 `postgres-password`，无需拼进 URL。跨主机连接请配置可信 CA 和 `sslmode=verify-full`。
- 先在副本目录执行 `docker compose --env-file /dev/null down` 再结束演练。该命令保留绑定目录。不要将开发镜像作为正式版推送或用于升级旧站。

### 隔离验证

安装 Docker Compose v2、jq、OpenSSL、zip、unzip、curl 后，在仓库根目录运行。脚本仅在临时目录使用 Compose 副本，生成测试凭据、随机回环端口和独立数据卷。重建站点后复查会话、头像、旧图标、插件包和版本入口。双架构运行需要原生目标主机、已配置的模拟器，或为异构那次验证设置 `BOOKMARK_TEST_QEMU` 指向静态用户态模拟器，脚本只在测试容器中挂载它。

```bash
bash scripts/verify-go-site.sh binary
for arch in amd64 arm64; do
    bash scripts/build-go-site.sh --image "$arch" "bookmark-go:$arch"
    bash scripts/verify-go-site.sh "$arch" "bookmark-go:$arch"
done
```

## 账号与会话配置

Go 直接读取进程环境，沿用集成镜像和 Java 部署配置中的变量名。可选变量直接添加到 Go Compose 副本的 app 环境。

- 普通启动需要非空的 `JWT_SECRET`。同一站点重启应沿用密钥。首次启动无用户时，需要设置 `INITIAL_ADMIN_PASSWORD`，由 6 到 18 位字母、数字或下划线组成，创建的用户名为 `admin`，邮箱为 `admin@example.com`。登录后请修改密码和邮箱。已有账号时不会覆盖密码或授予管理员权限，初始化后可清空该变量。
- GitHub 登录使用 `GITHUB_CLIENT_ID` 和 `GITHUB_SECRET`。网页回调路径为 `/public/oauth/github`。如需出站 HTTP 代理，同时设置 `PROXY_IP`（主机名或 IP，不带协议）和 `PROXY_PORT`（1 至 65535）。换取令牌和获取用户资料均通过该代理，连接失败时不会回退直连。两项均非空但端口无效时拒绝启动。任一项为空时沿用 Go 默认 HTTP 传输行为。全局配置仅公开 GitHub 客户端 ID 和显式代理是否启用（`proxyExist`），不返回密钥、代理地址或端口。
- 找回密码与换邮箱使用 `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME` 和 `SMTP_PASSWORD`。用户名兼作发件邮箱。默认 465 端口使用隐式 TLS，其他端口要求 STARTTLS。换邮箱还需设置包含协议及非默认端口的公开站点地址 `BOOKMARK_HOST`，确认页为 `/public/verifyEmail?key=…`。未配置邮件时不会启用固定验证码。
- `jwt-token` 继续传递带有字符串 `userId` 和秒级 `exp` 的 JWT。短会话 2 小时，注册及记住登录为 300 天。插件会话继承原到期时间，独立退出。服务端按完整令牌的 SHA-256 摘要查询会话，实时校验账号状态与管理员身份。重置密码同时撤销该账号的全部会话，个人中心正常改密沿用原登录态。连续输错 5 次后，同一登录标识锁定 30 分钟。验证码有效期 15 分钟，换邮箱链接有效期 24 小时，重新申请会替换旧值。
- 支持直接校验 Java 1.6.0 保存的密码。新设密码使用独立随机盐和 PBKDF2-HMAC-SHA256。**安全兼容差异**为 `GET /user/currentUserInfo` 保留 `password` 字符串键并固定返回空串，避免像 1.6.0 一样向客户端返回凭据哈希。客户端仍可通过 `noPassword` 判断是否设置了密码。

## 个人中心和站点配置

- `BOOKMARK_FILE_SAVE_PATH` 指向上传目录，默认使用工作目录下的 `storage/uploads`。沿用旧站数据时保留 `files/public` 这一层，集成镜像中的对应目录为 `/opt/files/files/public`。Go 仅公开 `/files/public/` 下的普通文件，不提供目录列表。个人头像限制为 200 KiB。
- `BOOKMARK_BING_HOST` 未设置时使用 `https://cn.bing.com`，设为空字符串可关闭下载，继续使用已有背景。启动后异步获取每日一图，随后每两小时及本地午夜刷新，下载失败保留上次的 `/files/public/bing.jpg`。全局配置读取数据库中的本站业务值，插件版本由构建时嵌入的发布文件提供。
- 通过鉴权的非公共请求按账号记录最近活动，每五分钟批量写入 PostgreSQL，正常停服时再写入一次。进程异常退出可能丢失上次写入后的活动时间。反馈、公告已读状态和个人搜索设置在请求内持久化。
- 完成 Java 对照构建后，在仓库根目录运行 `python3 scripts/verify-go-profile.py`。脚本使用 Python 标准库、本地背景替身、随机回环端口和一次性容器，对照 Java 1.6.0 与 PostgreSQL 16、17、18 上的 Go 服务，验证个人信息、头像、搜索引擎、公告、反馈、全局配置及 Go 重启后的持久化。换邮箱成功路径和过期链接使用下方 PostgreSQL 矩阵的邮件替身验证。

## 网站图标

Go 内置默认网站图标 `/static/img/default-website-icon.svg`。书签事务只标记缺少图标的 HTTP(S) 目标，后台按域名和端口复用结果。使用 `golang.org/x/net/html` 解析网页声明，使用 `golang.org/x/image` 解码 WebP、ICO 中的位图并缩放。成功后保存 32px PNG 至公开上传目录的 `site-icons/`，在更新书签的同一事务内推进用户版本。客户端提供的有效 Base64 图片仅用于该书签。

默认拒绝内网和特殊用途地址。只有信任全部用户及其书签目标时才设置 `BOOKMARK_ICON_ALLOW_PRIVATE=true` 并重启 Go 服务。这会允许用户触发向内网服务的请求。每次连接均检查解析结果，直接连接已检查的地址，不使用出站代理。最多同时处理 4 个域名，每个任务限时 8 秒，每次请求最多重定向 4 次。网页上限 512 KiB，图片上限 1 MiB、宽高各 1024px。失败后保留默认图标，可通过 `POST /bookmark/updateCurrentUserIcon` 重试本人缺失的图标，管理员通过 `POST /user/updateAllUserIcon` 重试全站缺失的图标。

按下节安装网页依赖和 Firefox，在仓库根目录执行 `bash scripts/verify-site-icons.sh`，验证 PostgreSQL 16、17、18、回环站点替身和真实书签管理页。Java 对照入口仍使用原配置。

## 个人书签树和检索

- 同一用户的树写入先锁定账号行，在一个事务中完成变更并递增版本。整树快照在可重复读事务中返回同一时点的用户 ID、版本和树。网页与插件继续按目录路径和完整 URL 检索。
- Go 标准库没有汉字转拼音功能，使用纯 Go 本地字典 `github.com/mozillazg/go-pinyin` 生成全拼和首字母，沿用 `标题小写||全拼||首字母||URL 前缀` 格式。多音字按字典首读音处理。对照样本「重庆银行音乐」在 Java 1.6.0 为 `chongqingyinhangyinyue||cqyhyy`，Go 为 `zhongqingyinxingyinle||zqyxyl`。
- 安装 Firefox、Node.js 和网页依赖（在 `bookmark_front` 执行 `pnpm install --frozen-lockfile`）后，在仓库根目录运行 `bash scripts/verify-bookmark-tree.sh`。脚本在 PostgreSQL 16、17、18 上验证接口、并发和回滚，在 18 上用 Firefox 验证网页缓存与侧栏检索逻辑。对照 Java 时运行 `bash scripts/verify-bookmark-tree.sh --java http://127.0.0.1:端口`，只传入一次性测试站点，脚本会注册用户并写入数据。Java 的 `urlIconAddress` 应指向只返回失败的本地替身，避免真实网络请求及异步图标更新干扰版本断言。

## 数据库生命周期

- [PostgreSQL 迁移](../internal/postgres/migrations/)独立编号，与 Java MySQL Flyway V33 分开维护。只追加连续的 `V数字__中文描述.sql`，每个版本一个文件，使用可在事务内执行的 PostgreSQL 16 语法。启动先核对主版本下限，再用事务级咨询锁串行化初始化。未提交前不监听 HTTP。
- 仅空库可创建新站。已有站点读取 `public.site_state` 的唯一记录，按 `schema_version` 补齐迁移。DDL、版本推进与结构校验在同一事务中完成。失败时检查日志、连接权限和备份，修复原因后重启。不要删除版本记录或手工跳过迁移。
- 独立迁移命令先单独提交 V1 和 `status='importing'`，再在一个事务内完成余下建表、数据转换和校验，最终才改为 `ready`。普通启动对未完成迁移、状态缺失的非空库和高于当前程序的结构版本一律拒绝。不要先用普通服务启动待导入的空库。

## 存量站点迁移预检

仅网页版版本号恰为 `2.0.0` 的程序允许预检。当前开发版本会拒绝，勿修改仓库的发布版本。先备份并暂停同步与写入，等待旧队列清空后停用旧应用，保留源库和上传目录。使用可读取源库的只读账号，按上文设置目标 `BOOKMARK_DATABASE_URL`，不要先启动 Go 服务。

```bash
"$TMPDIR/bookmark" migrate preflight --mysql-host 127.0.0.1 --mysql-port 3306 \
  --mysql-database bookmark --mysql-user bookmark_reader
```

默认在终端隐藏输入 MySQL 密码。非交互调用由调用方安全注入 `BOOKMARK_MYSQL_PASSWORD`，不接受密码参数。命令使用 go-sql-driver/mysql 连接源库，使用 x/term 控制终端回显。这两个新增依赖仅用于手动命令，无需安装 MySQL 客户端。

预检核对 Flyway V1 至 V33 连续成功的历史、脚本名、描述及校验值，允许旧应用默认的 V1 基线。PostgreSQL 至少为 16，所有非系统模式中均不能有表、视图、序列等关系。两端事务均只读。通过时退出码为 0，拒绝时输出原因并返回非零。通过只代表检查时满足准入条件，未导入或验证业务数据，也不会启动服务。实际迁移会在持有启动锁时重新核对目标。

在完成 Java 对照构建后，运行 `bash scripts/verify-migration-preflight.sh`。脚本使用 Java 包内的 Flyway 创建两种 MySQL 8.0 历史，在临时副本中构建网页版 2.0.0 和 2.0.1，使用随机回环端口和一次性 PostgreSQL 15 至 18 容器验证准入、拒绝和只读行为。

## 从 1.6.0 手动迁移到 2.0.0

1. 旧站先升级到 MySQL 8 的 Flyway V33。备份并验证源库和完整上传目录可恢复。暂停浏览器同步和其他写入，等待异步队列清空，停掉旧应用，保留停写后的最终备份。整个迁移期间不要修改源库或上传文件。
2. 准备独立的 PostgreSQL 16 或更高版本空库，按应用运行方式安全设置 `BOOKMARK_DATABASE_URL`。准备可读取全部源表的只读 MySQL 账号，在可信本地网络或安全隧道上连接。不要向目标库启动服务。即使已有更高正式版，跨库时也只使用网页版 **2.0.0** 的程序。
3. 下列命令自带预检。密码输入方式同上，报告仅包含统计和定位用的内部编号，仍应限管理员查看。示例中的地址、库名和只读账号需替换为现场值。

```bash
umask 077
./bookmark migrate transfer --mysql-host 127.0.0.1 --mysql-port 3306 \
  --mysql-database bookmark --mysql-user bookmark_reader > migration-report.txt
```

4. 核对退出码为 0 且报告最后有「迁移完成」。逐项校验源数等于导入数加跳过数，书签总数另加新建的「迁移恢复」目录数。每个受影响账号单独新建一个根目录，保留可还原的子树、ID、顺序，并推进该账号的书签版本。V33 可能残留指向已删除对象的 Pin、同步目录对或节点映射，报告逐条说明跳过原因。现存的同账号移出范围映射保留。历史回执按接受时的树和修订号核验，允许与当前树不同。新编号同时避开源自增高水位、历史引用和新增目录。
5. 保留原站地址，将 `BOOKMARK_FILE_SAVE_PATH` 指向包含 `files/public` 的原上传根目录或其完整副本。命令不复制或删除文件。旧域名图标缓存、废弃的 URL 权限表、待验证邮箱变更、会话、验证码和验证链接不导入。保留头像与书签图标引用，检索键统一重建。按上文配置 `JWT_SECRET`、站点地址和原有 OAuth 等业务参数。管理员确认后单独执行 `./bookmark`，重新登录，检查账号、搜索、Pin、文件可见性和同步状态，再恢复写入与同步。迁移成功的账号不会因 `INITIAL_ADMIN_PASSWORD` 被重建或提权。

### 失败、中断与重试

- 准入失败时修正版本、权限或改用专用空库。若身份冲突、账号凭据或状态无效、没有启用的管理员、存在跨账号引用或无法安全恢复的目录，先核对源站和备份，由管理员在受控副本中排除问题，重新确认 V33。程序不会猜测归属或补授管理员。
- 中断或提交结果不明时，保持停写，先确认迁移进程和数据库事务已结束。用目标库客户端只读查询 `SELECT to_regclass('public.site_state')`，存在时再查 `SELECT schema_version,status FROM public.site_state`。若为 `importing`，普通启动和重复迁移都会拒绝。保留失败库，准备另一个独立空库，更新目标连接，使用同一份停写源和新的报告文件重新执行。不要手改状态、删除表或在失败库上直接初始化。若没有状态表，也只对确认空白的专用目标重试。
- 若状态为 `ready`，可能在提交后丢失了输出。检查 V9、`accounts_initialized`、报告及实际数据，确认前勿开放站点。成功库拒绝再次导入。若无法核实，保留现场并另选空库重新演练。恢复写入之前可以停用新站并回到未改动的旧站。新站开放写入后直接切回旧库会遗漏新增或修改的数据，必须先停写并另行核对差异。

### 隔离迁移演练

准备好[可选的历史对照环境](development.md#可选的历史对照)后，在仓库根目录使用 Docker、Go、Node.js 24 及以上和 curl 执行 `bash scripts/verify-migration-transfer.sh`。脚本只在临时构建副本设置 2.0.0，使用一次性 MySQL、Redis 和 PostgreSQL 容器、随机回环端口和合成上传目录。它通过 `verify-sync-pairing.mjs` 在 Java 端制造响应丢失及后续网页修改，在 PostgreSQL 16、17、18 上迁移、重新登录、重放并重启复查。另测版本与非空库拒绝、账号和关联异常、复制书签时强制中断、并发启动、换库重试、已删高位 ID、恢复目录、源库快照及报告脱敏。脚本退出时清理本次资源。

## 增量验证

Go 变更补充单元测试，HTTP 变更同步扩展[对照用例](../internal/api/contract_test.go)。使用上述临时目录变量，从仓库根目录执行以下命令。矩阵脚本还需要 Bash、Docker、curl 和 GNU timeout。

```bash
go build -o "$TMPDIR/bookmark" ./cmd/bookmark
go vet ./...
go test -count=1 ./...
bash scripts/verify-go-postgres.sh
```

矩阵脚本使用独立容器、内存数据目录和随机回环端口，退出时清理。分别验证 PostgreSQL 16、17、18 的空库、V1 升级、重启保留配置、权限不足、失败回滚、迁移中断和异常状态，另用 15 验证拒绝启动。高于 18 的版本下限判断由单测覆盖。

### 复用客户端对照用例

对照基线为 1.6.0 的干净站点，未配置 GitHub 客户端和额外全局配置。指定独立站点的源地址，不含 API 前缀或末尾斜杠。若提供该站点普通用户的有效 jwt-token，还会检查登录状态和管理员 URL 拒绝访问。只对隔离测试站点运行，不要复用生产令牌。

```bash
BOOKMARK_TEST_ORIGIN=http://127.0.0.1:18088 go test -count=1 -v -run '^TestLiveContract$' ./internal/api
# Java 对照站点示例，先在本站注册并登录一个普通测试账号
read -rs -p '测试账号 jwt-token ' token
BOOKMARK_TEST_ORIGIN=http://127.0.0.1:8088 BOOKMARK_TEST_TOKEN="$token" \
  go test -count=1 -v -run '^TestLiveContract$' ./internal/api
unset token
```

对照按 JSON 字段和值比较，区分键缺失和显式 null。虽然 Java YAML 声明 non_null，1.6.0 的 JacksonConfiguration 实际调用 JsonUtil.configMapper 设置 ALWAYS。实测全局配置成功时包含 `"message":null`，无数据成功和错误响应保留 `"data":null`。五种业务码均返回 HTTP 200。

矩阵在每个受支持版本上创建隔离账号，验证管理员初始化、1.6.0 凭据、独立网页登录和插件授权、登录失败限制、禁用和删除、注销、改密及重置后重启。邮件与 GitHub 通过进程内替身验证，包含并发消费验证码、过期及重复验证、绑定和首次授权，无需配置真实外部服务。管理接口测试覆盖账号增删改查、最后一名启用管理员的并发保护、问题书签处理、拼音重建及失败回滚。永久删除账号会解除反馈关联，保留反馈内容。头像文件在事务提交后清理，失败的任务会在下次启动时及每 15 分钟重试。首页 Pin 允许匿名读取空列表，登录后只显示本人固定的书签和常用书签。

另有一组会注册临时账号并修改密码的对照用例，限一次性回环站点。Java 站点使用 `BOOKMARK_TEST_JAVA=1` 仅放宽上述密码字段差异。Go 站点不要设置该变量。

```bash
BOOKMARK_TEST_ACCOUNTS=http://127.0.0.1:18088 go test -count=1 -run '^TestLiveAccounts$' ./internal/api
BOOKMARK_TEST_JAVA=1 BOOKMARK_TEST_ACCOUNTS=http://127.0.0.1:8088 go test -count=1 -run '^TestLiveAccounts$' ./internal/api
```

### 书签导入、Pin 与访问计数

浏览器 HTML 由 `golang.org/x/net/html` 分词，支持省略结束标签的 Netscape 文件和 Firefox 描述。Java 忽略导入文件的 ICON。Go 保留本站 favicon 路径及完整解码并转为 32px PNG 的内嵌位图，过滤外站地址、SVG 和默认地球占位，以便后续补全图标。OneEnv 备份由纯 Go 的 `modernc.org/sqlite` 在私有临时目录只读打开，结束后删除副本，无需 SQLite 服务或 CGO。上传请求沿用 10 MiB 限制。

访问次数在 PostgreSQL 中按账号原子递增，成功响应时即可读回排序。常用书签按访问次数降序，同分按书签 ID 升序。Java 查询未指定同分顺序，响应中的 `visitNum` 仍按原契约为 0。

安装网页依赖后，使用 Node.js 24 及以上、Firefox 和 Docker 在仓库根目录运行。脚本覆盖 PostgreSQL 16、17、18，使用 Firefox 加载现有网页导出函数、HTTP 客户端和缓存，验证回导与检索。Java 对照站点应使用隔离 MySQL 和 Redis、可写的上传 `files` 子目录和本地图标替身。

```bash
bash scripts/verify-bookmark-extras.sh
bash scripts/verify-bookmark-extras.sh --java http://127.0.0.1:18088
```

### 首次同步与增量同步

V8 沿用 V6 的书签归属约束。覆盖时保留匹配节点的 ID、Pin 和其他浏览器的映射，删除节点时级联清理关联记录。V7 触发器为新增的缺图链接及 URL 发生变化的链接安排图标获取。同步树不返回图标，普通书签树和首页 Pin 可读到默认网站图标或已获取的图标。

使用 Docker、Node.js 24 及以上和 Chrome for Testing 执行以下命令。脚本自动查找 Playwright 缓存中的 Chromium，也可用环境变量 `CHROME` 指定可执行文件。每次启动独立的数据库和站点，打包本站插件并使用临时浏览器配置。仅在测试副本中预授予书签权限。

```bash
# 仅历史对照需要 JDK 和 Maven，可单独执行 bash scripts/verify-sync-pairing.sh --java
for image in 16-alpine 17-alpine 18; do
  bash scripts/verify-sync-pairing.sh "$image" || exit 1
done
```

用例覆盖合并、双向覆盖预览与确认、过期及重试、重新登录、解除配对、跨账号和范围检查。真实插件在首次合并时对齐顺序不同的同层节点，并按两端基线合并离线编辑，验证同字段最后接受的值和删除优先。回环代理在应用提交后中断同步响应，恢复前再从网页修改同一节点。Go 另验证并发提交、事务回滚、图标排队、移动后清理映射、删除根目录后清理配对，以及重启后的原操作重放。

每个目录对沿用 V33 的最近一次回执。查询 `state` 时传入匹配的 `operationId`，`acceptedOperation` 返回提交时的树、修订号及字符串毫秒时间，顶层仍返回当前树和修订号。重试同一操作会得到 `replayed: true`。其他操作必须基于当前 `revision` 提交。仅补齐映射会改变 `revision`，保留 `appRevision` 和网页书签版本。

跨库演练可在隔离的 1.6.0 测试站点运行 `node scripts/verify-sync-pairing.mjs "$java_origin" --java "$TMPDIR/replay.json"`，迁移后在目标测试站点运行 `node scripts/verify-sync-pairing.mjs "$go_origin" --restart "$TMPDIR/replay.json"`。脚本使用合成账号重新登录，验证历史回执、当前树、操作重放和版本。两个地址均须使用随机回环端口。

性能验证按单用户 50,000 条书签准备数据。Java 1.6.0 与 Go 的 `/apply` 每次最多接收 10,000 个节点，目录和链接均计数，配对根不计数。插件提交整个配对子树，不能将同一目录的节点切成多批提交，否则缺席的节点会被删除。可选择五个互不重叠的目录分别同步，每个子树不超过上限，单独记录整树读取和每个目录对的同步耗时。

单用户三档对照、优化前后数据和复测命令见[后端性能报告](backend-performance.md)。该测试使用 50 个各含 1,000 条链接的独立目录覆盖 50,000 条书签。
