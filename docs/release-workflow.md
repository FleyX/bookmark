# 正式发布指南

自托管只需按[部署](../DEPLOY.md)和[升级](upgrade.md)指南使用已发布的镜像。贡献者向 `dev` 提交改动，保留当前版本号。

## 公开标签发布流程

[GitHub Actions 工作流](../.github/workflows/release.yml)和[发布校验](../scripts/release.mjs)只接受新建的 `vX.Y.Z` 标签推送，三段均为十进制整数且无多余前导零。分支、预发布和旧格式标签不发布。工作流不持有官网凭据，也不部署官网。

发布者审核并合入目标提交，推送指向该发布提交的正式标签。GitHub 收到标签后校验版本及文案，运行 Go 单测、vet 和集成程序交叉编译、前端构建和 lint、插件打包及双架构站点检查。成功后向两个公开仓库发布同一份 Linux AMD64 和 ARM64 镜像，标签只有 `X.Y.Z` 和 `latest`，匿名核验通过后创建对应的唯一正式 GitHub Release。

维护者可在本地用私有自动化完成计划、一次确认、同步、核验和官网更新。它不属于公共工作流。其他发布者可直接在有权限的 GitHub 仓库按上述标签流程操作；自行发布到其他镜像仓库前，需调整发布校验中的仓库名和工作流的登录配置。

## 本地验证发布链路

运行[开发验证](development.md)和 `node --test scripts/release.test.mjs`。后者在本地 OCI 目录模拟两仓和 GitHub，覆盖部分失败、按原摘要恢复、旧任务不得倒退 latest、匿名拉取及 Release 核验。不要为演练推标签。首次 Go 正式发布须在定版环节核实网页版为 2.0.0，插件仍按实际改动独立判断。

以下命令在全新工作树安装网页依赖后执行，需支持 OCI 目录导出的 Buildx、regctl、双架构运行环境和开发指南列出的工具。CI 使用同一构建目录，另加来源、提交和版本标签。根目录 Dockerfile 只接收两个交叉编译产物。每个平台从本地索引导出镜像，验证 Compose 启动、重建、登录、头像和会话持久化、路由、两处版本与本站 ZIP。无全局模拟器时仅在 arm64 验证命令前设置 BOOKMARK_TEST_QEMU 为静态 qemu-aarch64 路径。

```bash
bash scripts/build-go-site.sh --release
docker buildx build --platform linux/amd64,linux/arm64 --provenance=false \
  --output "type=oci,tar=false,dest=$PWD/.scratch/temp/image" -f Dockerfile .scratch/temp/site-image
bash scripts/verify-release-image.sh amd64
bash scripts/verify-release-image.sh arm64
```

## 一次性配置

- 在 GitHub 保护正式标签，限制创建者，禁止改写和删除。只允许该工作流写入两个镜像仓库，避免外部写入绕过共用的并发锁。若启用不可变标签规则，保留 `latest` 可更新。
- 阿里云仓库 `registry.cn-hangzhou.aliyuncs.com/az3/bookmark` 须允许公开拉取。在 GitHub 仓库配置 Actions secrets `ACR_USERNAME` 和 `ACR_PASSWORD`，使用有推送权限的 ACR 用户名和访问凭证。
- GitHub Container Registry（GHCR）使用工作流自带的 `GITHUB_TOKEN`。允许 `packages: write` 发布 `ghcr.io/fleyx/bookmark`，允许 `contents: write` 创建 Release。若同名包已存在，在包的 Manage Actions access 中授权本仓库写入，并确认包可公开拉取。
- 首次推送创建的 GHCR 包默认私有。推送后在 GitHub 账号的 Packages → bookmark → Package settings → Change visibility 中确认包内容可以公开，再设为 Public。若匿名核验已失败，在原运行选择 **Re-run all jobs**，随后用 `./local/release.sh resume` 恢复中断的本地发布。无需重推标签，工作流会复用已上传的版本镜像。
- CI 发布工具 `regctl` 用于在本地 OCI 目录和两个仓库之间保留原始多架构清单及所有层。工作流通过 `go install github.com/regclient/regclient/cmd/regctl@v0.8.3` 安装。离线逻辑测试使用 Node.js 24、Bash 和该命令，运行 `node --test scripts/release.test.mjs`，不需要仓库凭据。

## 定版与确认

本项目以 Gitea 上数值最大的正式标签为基线，兼容历史两段式和无 `v` 前缀的标签。缺少的末段按零比较。先将 master 合入 dev 并处理冲突，再审核基线到目标 dev 提交的提交记录、代码差异、插件内容和数据库迁移。开发期间不提前改版。

- 网页版采用三段式版本，严格高于基线和现存 `appVersion`。例如首次基线 `1.4`，现存网页版 `1.5`，因此 `1.5.0` 仍不足以升级。
- 插件独立定版。检查插件目录和打包时注入的内容，未变则原样保留 `pluginVersion`。有变更时提升为三段式，每段 0 到 65535，无多余前导零且不能全为零。首次现存插件版本为 `1.1`。
- 确认前列出基线、目标提交、两个版本的现值和建议值、理由、更新日志、Release 正文、兼容性及升级提示。分支、基线或文案在确认前后有变时重新审核。

## 提交确认文案

确认后，将 `CHANGELOG.md`、`bookmark_front/public/static/version.json` 和 `docs/releases/vX.Y.Z.md` 一并纳入发布提交。更新日志在一级标题后添加 `## X.Y.Z` 小节。`appVersion` 必须是去掉标签前缀 `v` 的值，插件版本独立。最后一个文件只放审核过的公开 Markdown 正文，UTF-8、LF，示例如下。

```md
## 变更摘要

- 改进书签检索。

## 升级注意事项

升级前备份数据库和上传文件。
```

两节均须非空。正文按 Git 对象读取，CRLF 转 LF，删除文件末尾一个换行，其余内容原样传给 GitHub。Release 的名称和 `tag_name` 均为 `vX.Y.Z`，`target_commitish` 为完整发布提交 SHA，`draft` 和 `prerelease` 均为 `false`。无需额外触发请求或传递私有参数。

只合入审核过的 dev 提交。在 Gitea 原子推送 master 和指向发布提交的正式标签，再将发布提交合回最新 dev，保留并行开发提交。发生冲突时停止并人工合并，禁止强制覆盖。等待 Gitea 将标签和提交同步到 GitHub。

## 核验发布结果

Go 首次正式发布还需从独立环境按公开指南进行空库安装和旧库迁移，复核两仓的公开拉取、两种架构的实际启动、插件下载和升级提示。官网只部署已核验的正式版，完成后核对对外版本。

1. 保存确认的标签、发布提交 SHA 和规范化正文。先核对 GitHub 同步后的标签解引用为该 SHA，且提交中的文案与确认记录一致。读取目标仓库 `actions/workflows/release.yml` 得到工作流 ID。
2. 用该工作流的 `runs?event=push&head_sha=<SHA>` 查找记录。只接受目标仓库自身的 `push`、对应工作流 ID 和路径、`head_sha` 及完整 `display_title`（`Release vX.Y.Z @ <完整 SHA>`）全部匹配的唯一运行。记录 `id` 和 `run_attempt`，重试沿用同一个运行 ID 并等待新尝试。轮询该 ID，要求最新尝试 `status=completed`、`conclusion=success`，并核对该尝试中 `release` 作业成功。跳过、取消、超时、歧义和任何不匹配均停止。
3. CI 在两仓匿名拉取完整镜像并验证 Linux AMD64/ARM64、版本和提交。取该次成功的 `release` 作业中唯一成功的 `Verified index sha256:…` 步骤，将完整的 `sha256:…` 记为 `index`。重试时必须匹配已记录的摘要。缺失或不一致时停止。
4. 本地发布脚本会自动传入该摘要。手动核验时，在发布提交的干净 checkout 根目录使用已登录的 `gh` 和 Node.js 24 执行下列命令。本机核对 GitHub 标签、唯一正式 Release 的元数据和正文，并匿名读取两仓版本与 `latest` 的四份索引。四者均需包含双架构并匹配 CI 摘要。本机无需安装 `regctl`，也不下载镜像层。只接受退出码 0，保留输出摘要。若已有更高正式版，禁止推进旧版官网部署。

```bash
RELEASE_INDEX="$index" GITHUB_REPOSITORY="$owner_repo" GITHUB_REF="refs/tags/$tag" GITHUB_SHA="$release_sha" \
  node scripts/release.mjs verify
```

## 失败与重试

从确认到核验完成，保留原计划、标签、发布提交、Actions 运行 ID 和尝试次数。中断后先核对远程引用，已推送的标签必须指向原提交。只补未完成的步骤，重复核验时沿用原记录。不要把中途生成的标签当成下一轮定版的起点。

查看 Actions 失败步骤和摘要中已核对的提交、版本、镜像摘要及 Release ID。排除故障后对原运行执行 **Re-run all jobs**，沿用原标签、提交及文案。不要删除标签、覆盖已有版本或重新定版。

首次生成一份双架构 OCI 镜像，若任一仓已有匹配版本，按摘要取回原镜像。两个平台分别启动隔离站点，核对网页、API、版本和插件后才允许写仓。先补齐两个版本标签，再推进两个 `latest`，匿名核验成功后才创建或复用 Release。部分写入会保留。版本、提交、清单或文案冲突，以及无法判断现有版本时均停止，需人工核对。若网站部署单独失败，重新核验原成功运行和产物即可。

## 官网更新与重试

官网只能使用完成上述核验的正式版。首次从旧站切换须单独安排维护窗口，先按[升级指南](upgrade.md)备份、停写、排空队列和停用旧应用。在新项目中固定已核验的 2.0.0 镜像，用 MySQL V33 和空 PostgreSQL 16+ 手动迁移并核验，之后才可启动。不得对原 MySQL 项目直接换镜像或让自动化先启动空库。官网之外完成演练，不在官网试运行开发版。

后续 Go 版本复用已切换的 Compose 项目。普通启动只升级 PostgreSQL 结构，发布脚本不自动备份、转换或回退。

常规更新核验通过后，脚本只拉取官网应用镜像。拉取的镜像摘要必须与 CI 一致，随后仅更新应用服务并等待健康检查通过。核对运行镜像 ID，再从公网检查首页、全局配置接口和静态版本文件。网页版和插件版本须与发布记录一致，接口返回的插件版本也须与静态文件一致。

官网更新失败时保留发布记录和产物。先确认容器状态，若迁移失败则核查数据库，若容器健康但公网版本不符则检查代理和缓存。排障后按原记录重新核验并重试官网部署，无需重发标签。
