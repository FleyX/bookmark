# 参与签签世界

欢迎改进文档、复现问题和提交代码。先搜索[现有 Issues](https://github.com/FleyX/bookmark/issues)，功能建议请说明使用场景和预期结果。涉及账号、权限或数据泄露的问题请走[私下反馈](SECURITY.md)。

1. 从最新 `dev` 建立分支，按[本地开发指南](docs/development/README.md)启动隔离环境。阅读[项目术语](CONTEXT.md)、[相关决策](docs/adr/)和改动目录下的维护说明。
2. 每次聚焦一个问题，保持相邻代码风格。优先使用已有依赖，确需新增时先讨论理由。提交信息用中文，例如 `fix: 修复书签导出顺序`。
3. 向 `dev` 发起 PR，说明改动、验证结果和未覆盖场景。界面改动附示例数据截图。不要提交部署配置、真实书签、密钥、构建产物或本地脚本。开发期间保留现有版本号，正式发布时统一定版和填写更新日志。

## 按改动范围验证

- **后端**　在根目录执行 `go test -C backend -count=1 ./...` 和 `go vet -C backend ./...`。使用 gofmt，业务变更补单元测试。新增公共 URL 或管理员 URL 更新 [permissions](backend/internal/api/api.go) 及授权测试，其他请求默认要求登录。
- **数据库**　在 [PostgreSQL 迁移目录](backend/internal/postgres/migrations)追加连续的 `V数字__中文描述.sql`，不要改已发布的迁移。执行 `bash backend/scripts/verify-go-postgres.sh`，说明旧数据影响、备份和回退条件。
- **前端**　在 `frontend` 执行 `pnpm build` 和 `pnpm lint`，验证相关页面和交互。
- **插件**　用[本地打包命令](docs/development/README.md#插件和集成验证)生成站点专用 ZIP，检查授权范围、登录、侧栏和收藏。涉及同步时用测试目录验证合并、覆盖和删除。
- **部署或文档**　核对公开示例与实际配置，检查链接。修改安装或迁移步骤时，用独立数据演练并记录结果。
