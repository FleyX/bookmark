# Go 后端本地开发与 1.6.0 对照

当前阶段可独立启动 API，验证 PostgreSQL 生命周期、全局配置和 HTTP 契约。Java 站点、Compose、发布镜像和 `start-local.sh` 仍沿用[现有开发流程](development.md)。普通启动只需要 PostgreSQL，不加载根目录环境文件，不连接 MySQL、Redis 或外部图标服务。请使用独立的空数据库和空闲端口。

## 构建和启动

在仓库根目录使用 Go 1.25 或更高版本。标准库提供 HTTP、JSON 和资源嵌入，新增的直接依赖 pgx/v5 提供 PostgreSQL 驱动和连接池。构建时嵌入[本站版本文件](../bookmark_front/public/static/version.json)及 SQL，运行二进制无需源码、Node.js 或 Java。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
go build -o "$TMPDIR/bookmark" ./cmd/bookmark
```

以下 Bash 示例创建一次性的 PostgreSQL 18，密码和禁用 TLS 的设置仅供本机隔离验证。也可直接设置 `BOOKMARK_DATABASE_URL` 指向 PostgreSQL 16 及以上的专用库，账号须有在 public 中建表和升级这些表的权限。

```bash
pg=$(docker run -d --rm --tmpfs /var/lib/postgresql -p 127.0.0.1::5432 \
  -e POSTGRES_DB=bookmark -e POSTGRES_PASSWORD=local-only postgres:18)
until docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres -d bookmark; do sleep 1; done
export BOOKMARK_DATABASE_URL="postgres://postgres:local-only@$(docker port "$pg" 5432/tcp)/bookmark?sslmode=disable"
export BOOKMARK_LISTEN=127.0.0.1:18088
"$TMPDIR/bookmark"
```

另开终端运行 `curl -fsS http://127.0.0.1:18088/bookmark/api/common/config/global`，确认 `code` 为 1。按 Ctrl+C 或发送 SIGTERM 停服，在原终端再次运行 `"$TMPDIR/bookmark"` 可复用数据。测试结束后停服并运行 `docker stop "$pg"`，上述临时库随容器销毁。监听地址默认是 `127.0.0.1:18088`，可设为 `127.0.0.1:0` 让系统分配端口，实际地址见日志。

## 数据库生命周期

- [PostgreSQL 迁移](../internal/postgres/migrations/)独立编号，与 Java MySQL Flyway V33 分开维护。只追加连续的 `V数字__中文描述.sql`，每个版本一个文件，使用可在事务内执行的 PostgreSQL 16 语法。启动先核对主版本下限，再用事务级咨询锁串行化初始化。未提交前不监听 HTTP。
- 仅空库可创建新站。已有站点读取 `public.site_state` 的唯一记录，按 `schema_version` 补齐迁移。DDL、版本推进与结构校验在同一事务中完成。失败时检查日志、连接权限和备份，修复原因后重启。不要删除版本记录或手工跳过迁移。
- 独立迁移命令后续应在首次建表的同一事务中设置 `status='importing'`，与首批数据一起或更早提交，最终校验成功后才改为 `ready`。普通启动对未完成迁移、状态缺失的非空库和高于当前程序的结构版本一律拒绝。不要先用普通服务启动待导入的空库。

## 存量站点迁移预检

仅网页版版本号恰为 `2.0.0` 的程序允许预检。当前开发版本会拒绝，勿修改仓库的发布版本。先备份并暂停同步与写入，等待旧队列清空后停用旧应用，保留源库和上传目录。使用可读取源库的只读账号，按上文设置目标 `BOOKMARK_DATABASE_URL`，不要先启动 Go 服务。

```bash
"$TMPDIR/bookmark" migrate preflight --mysql-host 127.0.0.1 --mysql-port 3306 \
  --mysql-database bookmark --mysql-user bookmark_reader
```

默认在终端隐藏输入 MySQL 密码。非交互调用由调用方安全注入 `BOOKMARK_MYSQL_PASSWORD`，不接受密码参数。命令使用 go-sql-driver/mysql 连接源库，使用 x/term 控制终端回显。这两个新增依赖仅用于手动命令，无需安装 MySQL 客户端。

预检核对 Flyway V1 至 V33 连续成功的历史、脚本名、描述及校验值，允许旧应用默认的 V1 基线。PostgreSQL 至少为 16，所有非系统模式中均不能有表、视图、序列等关系。两端事务均只读。通过时退出码为 0，拒绝时输出原因并返回非零。通过只代表检查时满足准入条件，未导入或验证业务数据，也不会启动服务。后续写入命令仍须在导入事务内重新核对目标。

在完成 Java 对照构建后，运行 `bash scripts/verify-migration-preflight.sh`。脚本使用 Java 包内的 Flyway 创建两种 MySQL 8.0 历史，在临时副本中构建网页版 2.0.0 和 2.0.1，使用随机回环端口和一次性 PostgreSQL 15 至 18 容器验证准入、拒绝和只读行为。

## 增量验证

Go 变更补充单元测试，HTTP 变更同步扩展[对照用例](../internal/api/contract_test.go)。使用上述临时目录变量，从仓库根目录执行以下命令。矩阵脚本还需要 Bash、Docker、curl 和 GNU timeout。

```bash
go build -o "$TMPDIR/bookmark" ./cmd/bookmark
go vet ./...
go test -count=1 ./...
bash scripts/verify-go-postgres.sh
```

矩阵脚本使用独立容器、内存数据目录和随机回环端口，退出时清理。分别验证 PostgreSQL 16、17、18 的空库、V1 升级、重启保留配置、权限不足、失败回滚、迁移中断和异常状态，另用 15 验证拒绝启动。高于 18 的版本下限判断由单测覆盖。Java 仍可独立执行 `(cd bookMarkService && mvn clean install)`，临时目录配置见[开发指南](development.md)。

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

当前 Go 二进制无会话提供方，受保护请求均按匿名处理。常规 `go test` 使用 httptest 和仅测试中注入的普通用户验证完整五种业务码，包括 -3。密码重置目前只验证输入，合法输入和已授权的用户管理查询暂返回 HTTP 501。账号会话、密码重置、用户管理和主页背景获取由后续业务工单接入。
