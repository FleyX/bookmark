# 正式发布工作流与本地核验契约

工作流为 `.github/workflows/release.yml`。只接受新建的 `vX.Y.Z` 标签推送，三段均为十进制整数且无多余前导零。分支、预发布和旧格式标签不发布。工作流不持有官网凭据，也不部署官网。

## 一次性配置

- 在 GitHub 保护正式标签，限制创建者，禁止改写和删除。只允许该工作流写入两个镜像仓库，避免外部写入绕过共用的并发锁。两个仓库均须提前开通公开拉取。若启用不可变标签规则，保留 `latest` 可更新。
- 配置 Actions secrets `DOCKERHUB_USERNAME`、`DOCKERHUB_TOKEN`（可写 `docker.io/fleyx/bookmark`）和 `ACR_USERNAME`、`ACR_PASSWORD`（可写 `registry.cn-hangzhou.aliyuncs.com/az3/bookmark`）。允许工作流的 `GITHUB_TOKEN` 写入 Release。
- 发布工具 `regctl` 用于在本地 OCI 目录和两个仓库之间保留原始多架构清单及所有层。工作流通过 `go install github.com/regclient/regclient/cmd/regctl@v0.8.3` 安装。离线逻辑测试使用 Node.js 24、Bash 和该命令，运行 `node --test scripts/release.test.mjs`，不需要仓库凭据。

## 定版与确认

以 Gitea 上数值最大的正式标签为基线，兼容历史两段式和无 `v` 前缀的标签。缺少的末段按零比较。先将 master 合入 dev 并处理冲突，再审核基线到目标 dev 提交的提交记录、代码差异、插件内容和数据库迁移。开发期间不提前改版。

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

## 本地脚本如何放行官网部署

1. 保存确认的标签、发布提交 SHA 和规范化正文。先核对 GitHub 同步后的标签解引用为该 SHA，且提交中的文案与确认记录一致。读取目标仓库 `actions/workflows/release.yml` 得到工作流 ID。
2. 用该工作流的 `runs?event=push&head_sha=<SHA>` 查找记录。只接受目标仓库自身的 `push`、对应工作流 ID 和路径、`head_sha` 及完整 `display_title`（`Release vX.Y.Z @ <完整 SHA>`）全部匹配的唯一运行。记录 `id` 和 `run_attempt`，重试沿用同一个运行 ID 并等待新尝试。轮询该 ID，要求最新尝试 `status=completed`、`conclusion=success`，并核对该尝试中 `release` 作业成功。跳过、取消、超时、歧义和任何不匹配均停止。
3. 在发布提交的干净 checkout 根目录，使用已登录目标 GitHub 的 `gh`、Node.js 24 和同版本 `regctl` 执行下列只读核验（替换变量）。只接受退出码 0，保留输出摘要。核验覆盖 GitHub 标签、唯一正式 Release 的元数据和正文、两仓匿名拉取完整版本镜像、两个 `latest`、Linux AMD64/ARM64 清单和版本、提交标签。四份索引摘要必须一致。若已有更高正式版，禁止推进旧版官网部署。

```bash
GITHUB_REPOSITORY="$owner_repo" GITHUB_REF="refs/tags/$tag" GITHUB_SHA="$release_sha" \
  node scripts/release.mjs verify
```

## 失败与重试

从确认到核验完成，保留原计划、标签、发布提交、Actions 运行 ID 和尝试次数。中断后先核对远程引用，已推送的标签必须指向原提交。只补未完成的步骤，重复核验时沿用原记录。不要把中途生成的标签当成下一轮定版的起点。

查看 Actions 失败步骤和摘要中已核对的提交、版本、镜像摘要及 Release ID。排除故障后对原运行执行 **Re-run all jobs**，沿用原标签、提交及文案。不要删除标签、覆盖已有版本或重新定版。

每次先完成编译、测试、构建、lint 和插件打包。首次生成一份双架构 OCI 镜像，若任一仓已有匹配版本，按摘要取回原镜像。两个平台分别启动隔离站点，核对网页、API、版本和插件后才允许写仓。先补齐两个版本标签，再推进两个 `latest`，匿名核验成功后才创建或复用 Release。部分写入会保留。版本、提交、清单或文案冲突，以及无法判断现有版本时均停止，需人工核对。若网站部署单独失败，重新核验原成功运行和产物即可。
