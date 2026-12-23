# 迁移、备份和回退

[首次安装](../../DEPLOY.md) · [迁移规则](../adr/0014-go-postgresql-compatibility.md) · [正式版本](https://github.com/FleyX/bookmark/releases)

**MySQL 只能先升级到 Flyway V33，再用网页版恰为 2.0.0 的正式程序迁入独立空的 PostgreSQL 16+。** 即使已有更高版本，也要先完成这个步骤。开发构建不能替代正式版。普通启动只初始化或升级 PostgreSQL，绝不读取 MySQL。迁移命令退出后不会启动服务。

## 停写与备份

1. 先记录原版本、镜像摘要、数据库版本、挂载、域名、代理、密钥、邮件和 OAuth 配置。备份数据库、完整上传根目录、配置和旧版 Redis，在独立环境验证可恢复、能登录、目录完整。演练用独立项目名、网络、测试凭据和端口，关闭邮件外发和真实同步。
2. 查看旧库 `SELECT installed_rank,version,success FROM flyway_schema_history ORDER BY installed_rank`。未到 V33 时按原版指南逐步升级到 [v1.6.0](https://github.com/FleyX/bookmark/tree/v1.6.0)，再次备份。跨 V29 要核实可信管理员身份和启用状态。高于 V33、失败或历史不明时停止，不手改历史。迁移会检查脚本和校验值。
3. 通知用户暂停所有浏览器同步，关闭外部入口，禁止其他写入。保留旧应用运行直至处理中任务完成。旧版 Redis 使用实际库号检查 `LLEN bookmark_visit_num_plus`、`LLEN bookmark_update_version`、`LLEN bookmark_DELETE_es` 和 `ZCARD user:use_time_set`，确认持续为零、消费日志无错误、最近访问和变更已落库。未排空先排障，勿清队列。
4. 停止旧应用并防止自动重启，在原部署目录执行 `docker compose stop app`，分体部署改用 `docker compose stop front backend`。保留 MySQL 在线只读供转换。做停写后的最终备份，保留源库、旧上传和原站点文件不动。以下 Bash 示例针对旧集成版默认布局，先按现场修正路径、账号与实际服务名。外置服务用对应备份工具。

```bash
set -e
umask 077
backup="$PWD/backup-$(date +%Y%m%d-%H%M%S)"
mkdir "$backup"
docker compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --set-gtid-purged=OFF --no-tablespaces bookmark' > "$backup/bookmark.sql"
test -s "$backup/bookmark.sql"
tar -C storage/uploads -czf "$backup/uploads.tar.gz" .
docker compose exec -T redis redis-cli SAVE | grep -qx OK
docker compose stop redis
tar -C storage/redis -czf "$backup/redis.tar.gz" .
```

加密异机保存。验证时在独立空 MySQL 导入 SQL，使用相同版本与大小写配置。在空目录解开上传和 Redis 备份，用匹配的旧应用核对数据。任何一步失败先停止升级。不要覆盖唯一副本或将两套应用接到同一个可写目录。

## 手动转换

按[部署指南](../../DEPLOY.md)另建独立目录与项目名，固定核验过的 2.0.0 应用镜像，保持原公开地址，留空初始化管理员密码，设置新 JWT 密钥并恢复必要业务配置。上传备份完整解至新 `storage/uploads`，保留 `files/public` 层级与文件权限。迁移只保留引用，不复制文件。**不要先启动 app。**

只启动目标 PostgreSQL。外置库跳过第一条命令。为源 MySQL 准备仅有源库 SELECT 权限的账号，用受控的本地网络或安全隧道连接。下例的 mysql-source 必须能从迁移容器访问，不能填容器自身的 localhost。旧库只在 Docker 网络可见时，可将旧库所在网络作为 external 网络附加给临时 app 服务，保留目标库的默认网络，迁移后移除附加网络。不要将 MySQL 暴露到公网。

```bash
docker compose up -d --wait postgres
docker compose pull app
source_args=(--mysql-host mysql-source --mysql-port 3306 --mysql-database bookmark --mysql-user bookmark_reader)
docker compose run --rm --no-deps app migrate preflight "${source_args[@]}"
docker compose run --rm --no-deps app migrate transfer "${source_args[@]}"
```

交互时在终端隐藏输入密码，预检和转换分别输入。非交互时由密钥管理器临时注入 `BOOKMARK_MYSQL_PASSWORD`，在 `run` 后附加 `-T -e BOOKMARK_MYSQL_PASSWORD`，用 `umask 077` 和重定向另存每次报告，随后执行 `unset BOOKMARK_MYSQL_PASSWORD`。勿把密码写入参数、日志或常驻配置。独立程序沿用目标应用的 BOOKMARK_DATABASE_URL 和 PGPASSWORD，以上两条 run 命令的 `docker compose run --rm --no-deps app` 换成 `./bookmark`。

## 核验与启动

迁移保留原账号凭据和个人数据，重建书签检索键。废弃的权限表、域名图标缓存、待验证邮箱和临时会话不导入。迁移恢复目录会推进对应账号的书签版本。历史回执按操作接受时的树和修订号核验，允许与当前树不同。新增编号应避开旧库自增高水位和历史引用。


- 两次退出码均须为零。预检只检查准入。转换报告末行须包含「迁移完成」，逐类核对源数、导入数、跳过数、引用、归属、后续编号和差异。确认孤立子树按用户进入根下的「迁移恢复」目录，新增目录单列；核实失效 Pin、配对和映射的跳过原因。报告含内部编号，仅管理员保存。
- 在目标库查询 `SELECT schema_version,status,accounts_initialized FROM public.site_state`，核对版本、ready 和初始化状态。核对账号 ID、权限、禁用状态、目录和顺序、个人设置、统计、反馈公告、同步目录对及最近操作回执。发现差异先停止。
- 保持入口关闭，单独执行 `docker compose up -d --wait app` 或 `./bookmark`。旧会话、验证码和验证链接失效。用原账号重新登录，完成[上线检查](../../DEPLOY.md#上线检查与常见问题)，抽查搜索、头像、图标、Pin、私有文件拒绝访问和原配对状态。先在演练副本验证新增、重启和响应丢失后的重放。确认后再开放入口，逐台安装本站当前插件并重新登录、恢复原配对同步，无需重新配对或首次覆盖。

## 失败与回退

- 保持停写，停用新应用，保留脱敏报告、失败库和上传副本。确认迁移进程和事务已结束。源历史、凭据、归属或身份异常应在受控副本中核实，不能猜测归属或自动授予管理员。
- 提交结果不明时先查 `SELECT to_regclass('public.site_state')`，表存在再查状态。importing 拒绝启动与重复导入。ready 可能已提交但报告丢失，必须完整核验，成功库不能再次导入。状态缺失不证明为空。不能确认时保留现场，换另一个独立空库和新报告文件，从同一份停写源重试。禁止改状态、清表或开放半成品。
- 新站未接收写入时，可停用新应用，按原配置恢复旧库、Redis、原上传和旧应用，核对后再切入口。**开放新写入后直接切回旧库会遗漏新增、修改和删除，也会丢失后续同步结果。** 先暂停同步与写入，备份两边，核对差异并人工制定恢复方案。没有自动反向同步。

## Go 站点常规升级与恢复

阅读目标 Release 和[增量 SQL](../../backend/internal/postgres/migrations/)，固定目标镜像，暂停同步和写入，执行 `docker compose stop app` 并等待正常退出。备份配置、密钥、上传和 PostgreSQL。内置库在部署目录使用新建的私有备份目录执行

```bash
umask 077
backup="$PWD/backup-$(date +%Y%m%d-%H%M%S)"
mkdir "$backup"
docker compose exec -T postgres pg_dump -U bookmark -Fc bookmark > "$backup/bookmark.dump"
tar -C storage/uploads -czf "$backup/uploads.tar.gz" .
```

恢复演练时在独立项目中只启动空白 postgres，执行 `docker compose exec -T postgres pg_restore -U bookmark -d bookmark --exit-on-error < "$backup/bookmark.dump"`，恢复同一时间点的上传目录和配置。先用匹配版本验证，再演练升级。外置库使用对应客户端与账号。

正式升级只执行 `docker compose pull app` 和 `docker compose up -d --no-deps --wait app`，不同时升级数据库主版本。核对健康、镜像摘要、业务和两个版本入口后再开放。失败先停 app，确认旧程序兼容当前结构才可回退镜像，否则在独立空库恢复整套备份并评估备份后写入损失。
