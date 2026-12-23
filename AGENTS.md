# AGENTS.md — 签签世界

签签世界由 Go 服务提供网页、API、公开文件、本站插件下载、图标和后台任务。日常运行只依赖 PostgreSQL 16+，Compose 默认 18。

## 先确定改动范围

先读相邻代码、[项目术语](CONTEXT.md)和[相关架构决策](docs/adr/)。子目录优先遵守更近的 AGENTS.md。跨应用改动同时阅读涉及的规范。

| 范围 | 开发规范 | 详细说明 |
|---|---|---|
| 服务与数据库 | [backend](backend/AGENTS.md) | [分层与配置](docs/development/backend.md) |
| 网页 | [frontend](frontend/AGENTS.md) | [页面与状态](docs/development/frontend.md) |
| 浏览器插件 | [extension](extension/AGENTS.md) | [打包与调试](docs/development/extension.md) |
| 构建、集成与发布 | [scripts](scripts/AGENTS.md) | [按改动范围验证](docs/development/README.md#按改动范围验证) |

保留所在模块的风格。确需新增依赖时先说明理由并取得确认。新增配置同步检查 Go 入口、Dockerfile、Compose、启动和验证脚本、[部署](DEPLOY.md)及[升级](docs/deployment/upgrade.md)说明。

## 隔离与安全

在仓库根目录开始，工具可配置的临时目录均放在项目内。自动生成且位置不可配置的临时文件除外。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
```

- 一次性性能测试、临时验证脚本、采样数据和开发过程报告默认放在 `.scratch/`，只将后续开发、维护、发布或升级需要复用的内容纳入仓库。
- 严禁读取、打印或提交根目录 `.env` 内容，包括 Compose 隐式加载。不得在源码根目录执行 Compose。
- 演练使用项目内独立目录、模板副本、显式空环境文件、随机端口、测试凭据与独立数据。
- 只用合成数据和隔离站点。禁止操作官网 https://bm.fleyx.com 或真实部署数据。不可结束无关进程。

## 验证与交付

- 运行所有受影响模块要求的检查，相关验证必须全绿。常用命令见[本地开发](docs/development/README.md)。
- 保留 `jwt-token`、业务码 1、0、-1、-2、-3 和 JSON 空值约定。接口变化同步更新调用方和[接口契约测试](scripts/integration/verify-compatibility.py)中的路由、权限预期及相关用例。
- 客户端契约、权限或同步有变时，用隔离账号联调当前网页和本站当前插件。无需检出历史客户端。MySQL V33 一次性迁移另行验证。
- 开发完成后在根目录执行 `bash start-local.sh`，确认前端、后端和代理就绪。
- 仅向用户报告脚本输出的局域网网址及端口，不展示前端或 API 的回环地址。无局域网网址时说明未检测到局域网地址。

## 分支与发布

日常 PR 面向 dev。提交信息用中文，前缀参考 git log，如 `fix: `、`deploy: `。

开发期间沿用上次正式版版本号。[版本文件](backend/version.json)是唯一版本来源，网页与插件独立定版。仅[正式发布](docs/deployment/release.md)时更新。合入 master 后创建 vX.Y.Z 标签，由 GitHub Actions 校验双架构并发布双仓镜像和 Release。普通推送不发布，官网只部署已核验正式版。
