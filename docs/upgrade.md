# 迁移、备份和回滚

[首次安装](../DEPLOY.md) · [更新日志](../CHANGELOG.md) · [正式版本与升级注意事项](https://github.com/FleyX/bookmark/releases)

**启动新应用就可能执行 Flyway 迁移。** 先在隔离环境用备份演练，确认能恢复、能登录、数据完整，再安排正式切换。演练时使用独立网络、项目名、端口和数据目录，关闭外发邮件，不连接真实站点或浏览器同步配置。

## 升级前备份

1. 记录当前镜像版本和摘要、端口、公开地址、外层代理、数据库、Redis 和实际挂载路径。安全保存原配置、密钥及旧应用产物。不要在公开工单粘贴配置。查看目标标签的[迁移目录](../bookMarkService/web/src/main/resources/db/migration)，对照库中 `flyway_schema_history` 的版本和执行结果。
2. 暂停客户端同步，关闭入口、停止写入，等待队列处理完。集成版执行 `docker compose stop app`，旧版执行 `docker compose stop front backend`。保持数据库可用。下列命令在**原部署目录**按默认服务名运行，外置服务请用相应备份工具。
3. 按实际路径修改变量，在有读权限的 Bash 会话执行。示例备份整个上传目录及 Redis 数据。若数据库管理账号已轮换，先确认容器内的凭据仍有效。

```bash
set -e
umask 077
backup="$PWD/backup-$(date +%Y%m%d-%H%M%S)"
mkdir "$backup"
uploads="$PWD/storage/uploads"  # 旧版改为原 BOOKMARK_FILE_SAVE_PATH
redis_dir="$PWD/storage/redis"  # 旧版通常为 $PWD/data/redis

docker compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --set-gtid-purged=OFF --no-tablespaces bookmark' > "$backup/bookmark.sql"
test -s "$backup/bookmark.sql"
test -d "$uploads" && test -d "$redis_dir" || exit 1
docker run --rm --network none --entrypoint sh -v "$uploads:/source:ro" redis:7-alpine -ec 'tar -C /source -czf - .' > "$backup/uploads.tar.gz"
docker compose exec -T redis redis-cli SAVE
docker compose stop redis
docker run --rm --network none --entrypoint sh -v "$redis_dir:/source:ro" redis:7-alpine -ec 'tar -C /source -czf - .' > "$backup/redis.tar.gz"
tar -tzf "$backup/uploads.tar.gz" >/dev/null
tar -tzf "$backup/redis.tar.gz" >/dev/null
```

确认 Redis 保存返回 `OK`。将备份和配置加密另存到独立位置。**任一步失败就停止升级**，确认原库未发生迁移后用原配置恢复原服务。文件非空不足以证明可用，以下恢复步骤也可用于定期验证备份。

## 从旧版分体部署迁移

旧版由 `front` 和 `backend` 分别挂载静态文件和 JAR，新版改为一个 `app`。保留旧项目以便核对，不要覆盖原目录或让两套应用同时写同一个库。

1. 在名称不同的新目录按[首次安装](../DEPLOY.md#首次安装)下载目标标签的 `docker-compose.yml`、配置新环境，**先不要启动 app**。沿用公开地址、文件结构和必要的邮件、代理、OAuth 配置。内置 MySQL 的 root 和应用账号共用顶部的 `mysql-password`。已有用户时留空 `admin-password`。如选择轮换 `jwt-secret`，通知用户重新登录。
2. 恢复到空的 MySQL 数据目录。旧版常用 MySQL 8.0.16，使用逻辑导出导入，避免直接让新数据库打开原始数据文件。以下示例在新目录执行，`backup` 指向上一步的绝对路径。导入前确认目标库为空，此操作会替换同名表。
3. 上传目录必须保留 `files/public` 这一层。Redis 的示例适用于已验证兼容的独立快照；旧版 Redis 3.x、AOF、自定义持久化或共享实例需先确认格式、权限和恢复方案。不能确认时保留原实例与备份，暂停切换。

```bash
set -e
test -s "$backup/bookmark.sql"
mkdir -p storage/uploads
chmod 755 storage/uploads
docker compose up -d --wait mysql redis iconserver
docker compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot bookmark' < "$backup/bookmark.sql"
tar -C storage/uploads -xzpf "$backup/uploads.tar.gz"
docker compose stop redis
docker run --rm --network none --entrypoint sh -v "$PWD/storage/redis:/target" -v "$backup:/source:ro" redis:7-alpine -ec 'tar -C /target -xzf /source/redis.tar.gz'
docker compose up -d --wait --wait-timeout 240
```

确认容器内 Nginx 能遍历上传目录并读取公开文件，非公开文件仍须限制访问。对照迁移前后账号、书签数量和公开文件，使用**原账号**登录并确认书签目录、检索、管理员入口。再做[上线检查](../DEPLOY.md#上线检查与常见问题)，通过后切换代理入口并恢复写入。

**跨越 V29 的旧库**需提前记录可信管理员账号及其 ID。V29 删除旧角色表并将新增的 `isAdmin` 默认为 0，非空用户表不会再次初始化管理员。迁移后先由数据库管理员核对启用状态及身份，必要时为已确认的账号恢复管理员标记，验证至少一名管理员能登录后再开放入口。

## 已用集成镜像的常规更新

先保存当前配置和可回退的镜像摘要，阅读目标 Release，核对新版 Compose 与现有配置的差异。完成上面的备份后，在部署目录更新 `docker-compose.yml` 中的 `app.image` 标签（去掉 `v`），保留原有凭据和挂载。只拉取应用，避免顺带升级数据库。

```bash
docker compose config --quiet
docker compose config --images
docker compose pull app
docker compose up -d --wait --wait-timeout 240 app
docker compose ps
```

完成与首次安装相同的上线检查。若使用 `latest`，也需主动拉取和重建。不要用容器重启代替更新。

## 失败与回滚

- **拉取失败、尚未启动新应用**：恢复原配置和镜像，启动之前停下的服务，检查原版本。
- **迁移失败、历史异常或兼容性未知**：保持入口关闭，立即停止 `app`，保存脱敏日志和当前数据库状态。MySQL 可能已执行部分 DDL。不要反复启动、手改迁移历史、自动倒库或直接换回旧应用。先在副本核查已执行步骤，再人工决定修复或成套恢复。
- **仅应用异常**：只有确认没有待执行迁移、迁移历史未变且旧应用能读写当前数据时，才换回已记录的旧镜像和配置。重新核对容器实际版本及对外版本。
- **必须恢复备份时**：人工确认丢失备份后写入的影响，在隔离的空库和目录恢复同一时间点的数据库、上传文件、Redis 与配置，使用匹配的旧应用验证后再切换。保留故障现场，不覆盖唯一副本。
