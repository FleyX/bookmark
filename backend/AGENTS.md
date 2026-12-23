# AGENTS.md — Go 后端

使用 Go 1.25+ 和 gofmt。以下源码路径相对 backend，命令从仓库根目录执行。

## 模块与分层

先按[模块职责表](../docs/development/backend.md#业务模块与分层检查)确定归属。新模块在 `internal/<模块>/` 按需建层。

- Handler 在 HTTP 边界转换 DTO 和错误，经 Service 发起操作。
- Service 编排事务，只调用本模块 Domain、Repository 和其他模块公开 Service。
- Domain 离线表达业务规则，SQL 和持久化映射归 Repository。
- 禁止跨模块直连 Repository、循环依赖和全局数据库单例。依赖在 `cmd/bookmark` 显式注入。
- 目录移动和应用同步分别在账号锁下用同一事务完成跨模块写入。见[事务边界](../docs/adr/0016-bookmark-sync-boundary.md)。

## API 与存储

- 新增公共或管理员接口时更新 [permissions](internal/api/api.go) 和权限测试，其他接口默认要求登录。保留字段缺失、空值和空数组的差别。
- 在 [PostgreSQL 迁移目录](internal/postgres/migrations/) 追加连续的 `V数字__中文描述.sql`。使用 PostgreSQL 16 可事务化语法，同步版本和测试，禁止改已发布脚本。
- 跨库转换归 `internal/migration`，仅网页版 2.0.0 允许手动只读访问 MySQL V33 并写入独立空库。普通启动禁止导入。演练使用 [合成样本](scripts/testdata/)。
- `release.go` 直接嵌入 `version.json`。普通 Go 构建无需生成前端文件。

## 验证

修改业务逻辑必须补 Go 单测，模拟外部依赖。每次后端改动运行

```bash
go test -C backend -count=1 ./...
go vet -C backend ./...
```

用 `go test -C backend -count=1 -run '^TestArchitecture' .` 单独排查架构违规，按文件、行列和规则修复。数据库变更执行 `bash backend/scripts/verify-go-postgres.sh`。跨库变更执行预检和完整迁移演练。其余默认跳过的集成用例按[验证指南](../docs/development/README.md#按改动范围验证)补跑。
