# 从 1.x 升级到 2.0.0

**先暂停自动更新，不要在旧项目中拉取 `latest` 或替换应用镜像。** 2.0.0 将 Java、MySQL 和 Redis 切换为 Go 和 PostgreSQL。需要停机，把数据复制到新站。旧站保留到验收结束。使用托管站点的用户只需按管理员通知暂停同步，升级后重新登录并[恢复插件同步](#恢复插件同步)。

| 当前情况 | 从哪里开始 |
|---|---|
| 1.4 等早期版本、分体部署或数据库低于 V33 | 先按 [1.6.0 升级指南](https://github.com/FleyX/bookmark/blob/v1.6.0/docs/upgrade.md)完成备份、停写和升级。**旧模板也可能写着 latest，启动前固定为 `ghcr.io/fleyx/bookmark:1.6.0`** |
| 1.6.0 默认 Compose 部署 | 从下方第 1 步开始 |
| 外置数据库、独立程序或跨主机 | 先看[其他部署方式](#其他部署方式)，再按相同步骤备份、转换和验收 |
| 已使用 PostgreSQL 或准备全新安装 | 分别看 [2.x 常规升级](upgrade.md)或[首次安装](../../DEPLOY.md) |

V33 是 MySQL 中 Flyway 记录的数据库结构版本。只有**网页版恰为 2.0.0** 的正式程序允许转换 V33。即使已有更新版本，也要先完成本次迁移。跨越 V29 前记录可信管理员 ID，升级后核对管理员身份和启用状态。跨 V30 前检查孤立数据，详见 [1.6.0 升级注意事项](../releases/v1.6.0.md)。

## 1. 确认旧站和备份计划

以下示例适用于同一台 Linux 主机、Docker Compose v2、内置 MySQL 8.0 和 Redis、默认服务名与挂载。准备 Bash、curl、OpenSSL、tar 和足够存放备份与新库的磁盘空间。先在隔离环境用副本演练，使用不同的项目名、端口、网络、数据目录和凭据，关闭邮件外发和真实同步。

在**原部署目录**打开 Bash，以下代码块按顺序在同一会话执行。示例把新站放在相邻的 `bookmark-v2` 目录。核对路径后再继续。任何命令失败都先停止，参见[失败与回退](#失败与回退)。不要开启命令跟踪或公开配置、报告。

```bash
umask 077
set -o pipefail
old="$PWD"
new="$(dirname "$old")/bookmark-v2"
docker compose ps
docker compose images app
docker inspect -f '{{.Image}}' "$(docker compose ps -q app)"
old_sql() {
  (cd "$old" && docker compose exec -T mysql sh -ec \
    'export MYSQL_PWD="$MYSQL_ROOT_PASSWORD"; exec mysql -uroot -B bookmark')
}
old_sql <<'SQL'
SELECT installed_rank,version,success FROM flyway_schema_history ORDER BY installed_rank;
SELECT userId,username FROM user WHERE isAdmin=1 AND status=1;
SELECT COUNT(*) AS users FROM user;
SELECT COUNT(*) AS bookmarks FROM bookmark;
SQL
```

确认是原来的项目，历史连续到 33 且全部成功，至少一名可信管理员能登录。缺项、失败、超过 V33 或身份不明时不要继续，不要修改历史表。预检还会检查脚本、描述和校验值。

记录原应用版本、镜像 ID 和摘要、域名、端口、代理、挂载、数据库版本及配置。保留原容器和镜像，旧模板中的 `app.image` 固定为实际运行的旧版摘要或确认匹配的 `1.6.0`，不要重建。先做好独立备份并验证可恢复，再约定停机窗口。

## 2. 停机前准备新站

在 [Releases](https://github.com/FleyX/bookmark/releases) 确认 2.0.0 正式版已发布。新目录和 Compose 项目名必须未被使用。如果原项目名也叫 bookmark-v2，请先修改上一步的 `new`。使用默认目录名作为项目名，检查没有共用的 `COMPOSE_PROJECT_NAME` 或 `COMPOSE_FILE`。

```bash
mkdir "$new" && cd "$new" &&
  curl -fsSLo docker-compose.yml https://raw.githubusercontent.com/FleyX/bookmark/v2.0.0/docker-compose.yml
```

只编辑新目录中的模板。**不要按首次安装步骤启动 app**，普通启动会初始化空库，阻止导入。

- `app.image` 固定为 `ghcr.io/fleyx/bookmark:2.0.0` 或对应的阿里云镜像。
- `admin-password` 保留空字符串。分别使用 `openssl rand -hex 32` 生成新的 `jwt-secret` 和 `postgres-password`，保留模板中的锚点和引用。
- `BOOKMARK_HOST` 保持原公开地址。恢复需要的[邮件、GitHub 登录和代理配置](../development/backend.md#账号与会话配置)，确认使用 GitHub 登录的管理员也能重新登录。历史账号未设置密码时会保留空值，不能用空密码登录。未绑定 GitHub 或新站未启用 GitHub 登录的用户，可通过原邮箱找回密码。
- 验收前限制访问。使用同机反代时可映射 `127.0.0.1:8080:8080`，直连部署要先用防火墙限制到验收人员。新旧站不能同时占用同一端口。

旧模板没有公开 MySQL 端口。以下命令取出旧 MySQL 所在的网络名，给**一次性迁移容器**同时接入两个项目的网络。旧库在旧网络中的服务名是 `mysql`。如果打印出多个网络，先确定正确的网络并手动将 `old_net` 设为该名称。

```bash
cd "$old"
old_net=$(docker inspect -f '{{range $name, $net := .NetworkSettings.Networks}}{{println $name}}{{end}}' "$(docker compose ps -q mysql)")
printf '%s\n' "$old_net"
```

```bash
cd "$new"
cat > migration.yml <<YAML
services:
  app:
    networks: [default, source]
networks:
  source:
    external: true
    name: "${old_net:?旧库网络名不能为空}"
YAML
docker compose -f docker-compose.yml -f migration.yml config --quiet
docker compose config --images
docker compose pull app postgres
docker compose up -d --wait postgres
```

确认只有新数据库启动。不要映射数据库端口到公网，也不要将新库或上传目录指向旧站。

## 3. 暂停写入并做最终备份

通知用户分别导出两端书签，在每个 Chrome 配置文件的「同步设置」中逐对暂停同步，保留插件和本地数据。关闭外部入口和其他写入，先让旧应用继续处理队列。

```bash
cd "$old"
for queue in bookmark_visit_num_plus bookmark_update_version bookmark_DELETE_es; do
  docker compose exec -T redis redis-cli -n 0 LLEN "$queue"
done
docker compose exec -T redis redis-cli -n 0 ZCARD user:use_time_set
```

非默认配置将 0 改为实际 Redis 库号。旧版每 5 分钟处理一次活跃记录。重复检查，确认四项持续为零、消费日志无错误、最近访问和变更已落库。未排空先排障，勿清队列。

停止旧应用并禁止自动重建，保留 MySQL 在线。以下命令只适用于默认路径，使用旧站已有的 Redis 镜像只读打包文件，避免宿主机账号无权读取容器文件。

```bash
cd "$old"
backup=$(mktemp -d "$old/backup-XXXXXXXX")
printf '备份目录 %s\n' "$backup"
(
  set -e
  docker compose stop app
  cp docker-compose.yml "${backup:?}/"
  docker compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --set-gtid-purged=OFF --no-tablespaces bookmark' > "$backup/bookmark.sql"
  test -s "$backup/bookmark.sql"
  docker compose exec -T redis redis-cli SAVE | grep -qx OK
  docker compose stop redis
  for dir in uploads redis; do
    docker run --rm --network none --entrypoint sh \
      --mount "type=bind,src=$old/storage/$dir,dst=/source,readonly" \
      redis:7-alpine -ec 'tar -C /source -czf - .' > "$backup/$dir.tar.gz"
    tar -tzf "$backup/$dir.tar.gz" >/dev/null
  done
  echo "最终备份完成"
)
ls -lh "$backup"
```

只有看到「最终备份完成」才继续。必须有非空 SQL、两份通过校验的归档和配置。其他密钥、代理配置也要一并加密异机保存。按[旧版恢复步骤](https://github.com/FleyX/bookmark/blob/v1.6.0/docs/upgrade.md)在隔离副本用相同版本、相同大小写配置的空 MySQL 导入 SQL，恢复上传文件和 Redis，验证原账号能登录、目录完整。勿覆盖唯一副本。

迁移程序只复制文件引用。将上传备份解到新站的空目录，保留 `files/public` 层级，确认应用有读写权限。

```bash
cd "$new"
mkdir -p storage && mkdir storage/uploads &&
  tar -C storage/uploads -xzpf "$backup/uploads.tar.gz"
```

## 4. 预检和转换

以下操作仅适用于旧站默认内置数据库、未暴露端口且网络受控的情况。用旧库管理账号创建临时只读用户，密码随机生成。若同名账号已存在，停止并核实归属，不能复用或删除已有账号。

```bash
cd "$new"
reader_created=no
reader_password=$(openssl rand -hex 32)
old_sql <<< "CREATE USER 'bookmark_reader'@'%' IDENTIFIED BY '${reader_password:?}';" &&
  reader_created=yes &&
  old_sql <<< "GRANT SELECT ON bookmark.* TO 'bookmark_reader'@'%';"
```

只给本次命令传入密码。报告含内部编号，保存在私有备份目录中。预检通过只代表版本、迁移历史和目标空库等条件满足，业务数据在转换时检查。

```bash
migrate_site() {
  BOOKMARK_MYSQL_PASSWORD="${reader_password:?}" docker compose \
    -f docker-compose.yml -f migration.yml run --rm --no-deps -T \
    -e BOOKMARK_MYSQL_PASSWORD app migrate "$1" \
    --mysql-host mysql --mysql-port 3306 --mysql-database bookmark --mysql-user bookmark_reader
}
migrate_site preflight | tee "$backup/preflight.log" && echo "预检命令成功"
```

看到「迁移预检通过」和「预检命令成功」后才运行下一条。转换期间不要启动应用或恢复写入。每次重试使用新的报告文件名。

```bash
migrate_site transfer | tee "$backup/transfer.log" && echo "转换命令成功"
```

确认看到「转换命令成功」，检查报告最后一行是否包含 `迁移完成。网页版 2.0.0，未启动服务。`。缺少完成提示或连接中断时先[确认提交状态](#失败与回退)，不要重复导入。

确认迁移进程已结束后清理本次创建的账号和临时配置。失败放弃迁移时也要执行清理。若终端断开，重新核对本次创建的账号，由旧库管理员删除。只有显式指定 `-f migration.yml` 的命令才会接入旧网络。

```bash
if [[ $reader_created == yes ]]; then
  old_sql <<< "DROP USER 'bookmark_reader'@'%';" && reader_created=no
fi
unset reader_password
rm -- "$new/migration.yml"
```

## 5. 核验并切换

```bash
cd "$new"
docker compose exec -T postgres psql -U bookmark -d bookmark -c \
  'SELECT schema_version,status,accounts_initialized FROM public.site_state;'
```

当前 2.0.0 对应的预期值为 `9 | ready | t`。先对照报告和停写后的源库，再启动新应用。

- [ ] 账号、书签、Pin、个人设置、访问统计、反馈公告、同步目录对和映射的源数等于导入数加跳过数。核实已删除引用的跳过原因，无法解释的差异先停止。
- [ ] 账号 ID、管理员及禁用状态、归属、后续编号和同步回执校验通过。历史回执反映当时的树和修订号，可能与现在不同。
- [ ] 缺失父目录且归属明确的子树移到对应账号根下的「迁移恢复」，新增目录单列，对应账号书签版本会推进。搜索键会重建。旧权限表、域名图标缓存、待验证邮箱、旧会话、验证码和验证链接不导入。

保持外部入口关闭，使用普通模板启动，**不要再附加旧网络**。

```bash
cd "$new"
docker compose up -d --wait app
docker compose ps
```

- [ ] 用原管理员和普通账号重新登录，按[上线检查](../../DEPLOY.md#上线检查与常见问题)核对版本、插件下载、头像、图标和私有文件访问限制。
- [ ] 核对目录顺序、搜索、Pin 和原配对状态。新增、重启和同步请求中断后的重试先在演练副本验证。
- [ ] 确认后再切换反向代理或开放端口，通知用户重新登录。保留旧站和最终备份，旧应用继续停用。

## 恢复插件同步

升级前先分别导出两端书签，在「同步设置」中逐对暂停同步。升级后使用原 Chrome 配置文件、原站点和原账号。**不要卸载插件、清空插件数据或另选目录重新安装**。浏览器本地还保存着配对信息。需要更新时按[插件更新说明](../../HELP.md#chrome-插件)用本站 ZIP 替换原目录内容并重新加载。

逐台重新登录，在「同步设置」核对每个目录对，再恢复同步。正常情况下无需重新配对。若目录对缺失、根目录不符或出现首次同步预览，停止操作，保留两端备份并请管理员核对迁移报告。不要选择覆盖。

## 失败与回退

保持入口关闭，暂停同步，确认转换进程和事务已结束。若另开终端，先设置 `old` 和 `new` 为对应的绝对路径，并重新定义第 1 步的 `old_sql` 函数。保留脱敏报告、失败库和上传副本。预检失败没有导入数据，修复连接、权限、版本或空库问题后重新预检。转换中断时在新目录执行以下命令。

```bash
cd "$new"
docker compose exec -T postgres psql -U bookmark -d bookmark -c \
  "SELECT to_regclass('public.site_state');"
```

仅当返回表名时再查状态。未完成的库可能尚无 `accounts_initialized` 列。

```bash
docker compose exec -T postgres psql -U bookmark -d bookmark -c \
  'SELECT schema_version,status FROM public.site_state;'
```

| 状态 | 处理 |
|---|---|
| 无表或无法确认 | 不能据此认定为空。保留现场，换独立空库和新的报告文件，从同一停写源重试 |
| `importing` | 未完成，禁止启动、清表或修改状态。排查后换独立空库重试 |
| `ready` | 可能已经提交。禁止重复导入，先完整核验。若仅启动失败，检查配置和日志 |

**尚未接受新业务写入**时，可在清理迁移账号后停用新站，恢复原站。以下命令复用保留的旧容器、原库、Redis 和原上传目录，不拉取镜像。

```bash
cd "$new" && docker compose stop app
cd "$old" && docker compose start mysql redis
docker compose exec -T redis redis-cli ping
old_sql <<< 'SELECT 1;'
```

确认新应用已停止、Redis 返回 PONG、MySQL 返回 1 且旧容器镜像与记录一致，再在原目录执行 `docker compose start app`。验证登录、数据和文件后恢复原入口。原容器或数据已变动时，先在隔离环境用匹配镜像恢复整套备份。

**新站已接受写入后不能直接切回旧库。** 新增、修改、删除和同步结果不会反向复制。先停写并备份两端，核对差异后人工制定恢复方案。

## 其他部署方式

- **外置 MySQL** 由管理员对停写源创建仅有源库 SELECT 权限的临时账号，使用受控网络或安全隧道。用自己的客户端执行源库查询和备份。跳过旧网络配置和内置库账号命令，仍需拉取镜像、启动目标库。在第 4 步定义函数前执行 `read -rsp "MySQL 密码 " reader_password`，移除函数内的 `-f migration.yml`，改用容器可达的地址、端口、库名和账号。容器的 localhost 只指向自身。结束后清除密码变量并由管理员撤销临时账号。
- **外置 Redis** 按实际库号排空队列，使用对应的备份工具，不要停止共享实例。
- **外置 PostgreSQL** 按[外置库说明](../../DEPLOY.md#外置-postgresql)准备独立空库，跳过 postgres 服务的拉取和启动，使用相应客户端执行核验 SQL。
- **独立程序** 按[独立程序说明](../../DEPLOY.md#独立程序)准备 2.0.0 和目标库的 `BOOKMARK_DATABASE_URL`、`PGPASSWORD`。执行 `./bookmark migrate preflight` 和 `./bookmark migrate transfer`，分别追加上述四个 MySQL 参数，成功核验后才执行 `./bookmark`。交互时在终端隐藏输入密码。非交互时由密钥管理器临时注入 `BOOKMARK_MYSQL_PASSWORD`，用完立即清除，禁止写入参数、日志或常驻配置。
