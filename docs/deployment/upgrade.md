# 2.x 常规升级、备份与恢复

本文适用于已在使用 PostgreSQL 的站点。**仍在运行 1.x 时，请先按[从 1.x 升级到 2.0.0](upgrade-from-1x.md)迁移，不能直接换镜像。** 新站请看[首次安装](../../DEPLOY.md)。

## 升级前检查

1. 阅读[目标版本的升级注意事项](https://github.com/FleyX/bookmark/releases)，核对该标签的 Compose 模板、配置和[数据库增量脚本](../../backend/internal/postgres/migrations/)。确认中间版本有无必做步骤。
2. 在部署目录用 `docker compose ps`、`docker compose images app` 核对项目和应用。记录当前镜像摘要、数据库版本、挂载与代理配置，保留旧应用镜像。升级应用时不要同时更换数据库主版本。
3. 先在隔离副本演练备份、恢复和升级。正式操作前通知用户暂停同步，关闭入口，停止其他写入。

## 备份

以下命令在默认部署目录的 Bash 中执行。外置数据库请使用匹配版本的客户端和实际账号。任何一步失败先停止升级。

```bash
umask 077
backup=$(mktemp -d "$PWD/backup-XXXXXXXX")
printf '备份目录 %s\n' "$backup"
(
  set -e
  docker compose stop app
  cp docker-compose.yml "${backup:?}/"
  docker compose exec -T postgres pg_dump -U bookmark -Fc bookmark > "$backup/bookmark.dump"
  docker compose exec -T postgres pg_restore --list < "$backup/bookmark.dump" >/dev/null
  tar -C storage/uploads -czf "$backup/uploads.tar.gz" .
  tar -tzf "$backup/uploads.tar.gz" >/dev/null
  echo "备份完成"
)
```

确认应用已正常停止且看到「备份完成」。上传文件需要读取权限，遇到权限错误请使用有权限的账号重新备份。将数据库、上传目录、配置、密钥和代理设置加密异机保存。归档可读只代表格式检查通过，还需验证能恢复。

## 恢复演练

准备独立空目录和未使用的 Compose 项目名，复制与备份匹配的模板，使用隔离网络、不同端口和测试凭据，关闭邮件外发和真实同步。核对挂载指向新的空目录，应用镜像固定为备份时的版本。**先不要启动 app**。

在恢复目录执行以下命令，`backup` 指向上一步打印的绝对路径。目标必须是独立空库。如有失败，保留现场，另换空库重试。

```bash
docker compose up -d --wait postgres
docker compose exec -T postgres pg_restore -U bookmark -d bookmark --exit-on-error < "$backup/bookmark.dump"
mkdir -p storage && mkdir storage/uploads &&
  tar -C storage/uploads -xzpf "$backup/uploads.tar.gz"
```

核对数据库和同一时间点的上传文件恢复成功，再执行 `docker compose up -d --no-deps --wait app`。使用原账号检查登录、目录、搜索和头像，验证重启后仍可访问。完成后回到原部署目录。

## 更新应用

只修改原配置的 `app.image`，固定为目标正式版本号（去掉 v）或已核验的摘要，保留原凭据和挂载。按 Release 的要求补齐配置，确认输出的镜像和目标一致再继续。

```bash
docker compose config --quiet
docker compose config --images
docker compose pull app
docker compose up -d --no-deps --wait app
docker compose ps
```

按[上线检查](../../DEPLOY.md#上线检查与常见问题)核对镜像摘要、网页及插件版本、登录、书签、上传和同步状态。通过后再开放入口并恢复同步。

## 失败与回退

保持入口关闭，停止 app，保存脱敏日志及数据库状态。仅当新程序未更改数据库结构或确认旧程序能安全读写当前结构时，才可恢复原镜像和配置。否则在独立空库恢复整套备份并核验后再切换。若升级后已接受写入，先备份现状、核对差异并评估写入损失，不要直接覆盖。
