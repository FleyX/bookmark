# 1.6.0 与 Go 的兼容性及停机迁移演练

2026-12-22 在 Linux amd64 验证。开发树从 `9e887ad9` 快进到 `cb207655`，以下同步、迁移、客户端和路由结果使用含 14 同步优化的版本。Java 源码与 `v1.6.0`（`e64549e4`）相同。网页使用当前源码，含此前已合入的管理页时间和总数转换。旧插件取自标签 `1.4`（`f7994d23`），新插件从测试站下载。未改客户端、Java、版本文件、发布流程或生产数据。

**本轮结论**　两端 59 个有效方法与路径均实际返回过成功，51 个需要登录的接口均拒绝匿名，11 个管理员接口均拒绝普通用户。两端观察到的各路由业务码集合相同。PostgreSQL 16、17、18 均通过独立空库安装和从 V33 停机迁移、重启、原配对重放。下文列出兼容边界。该结论只适用于演练样本和列出的操作。正式切换还需单独核对[性能](backend-performance.md)、部署和发布条件。

## 接管复验

2026-12-22 在 3f4cf3d 工作树切换默认应用后，用 v1.6.0 标签归档重新构建旧版，复跑下方两组命令。59 条接口、权限拒绝、业务码集合、两个插件版本、三版 PostgreSQL 的同步与跨库重放通过。独立程序和双架构 OCI 镜像均通过[集成验证](release-workflow.md#本地验证发布链路)，包括 Compose 重建后的会话与上传。AMD64 原生运行，ARM64 使用静态 QEMU。另在外置 PostgreSQL 16 上启动单应用 Compose，备份并恢复至空库，核对状态 V9、ready 和账号已初始化。两仓失败重试使用本地 OCI 替身，未实际发布或更新官网。

## 复验方法

本机使用 JDK 25.0.5、Maven 3.9、Go 1.27.5、Node 26.13.1、pnpm 12.21、Firefox 162、Chrome for Testing 156.0.8078.4、Docker 29.10.1 和 Compose 5.8.1。需 Python 3、OpenSSL、keytool、jq、curl、zip/unzip、tar、Git 标签及 Docker 镜像 `mysql:8.0`、`redis:7-alpine`、`postgres:15-alpine`、`16-alpine`、`17-alpine`、`18`。Chrome 默认从 Playwright 缓存查找，也可设置 `CHROME`。按[历史对照说明](development.md#可选的历史对照)准备标签，从根目录执行以下 Bash 命令。

```bash
set -euo pipefail
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
export TMP="$TMPDIR" TEMP="$TMPDIR" JAVA_TOOL_OPTIONS="-Djava.io.tmpdir=$TMPDIR -XX:ActiveProcessorCount=2"
export MAVEN_OPTS="-Djava.io.tmpdir=$TMPDIR" GOMAXPROCS=2
bash scripts/java-baseline.sh  # 只在临时目录构建 v1.6.0
(cd bookmark_front && pnpm install --frozen-lockfile && pnpm lint)
go test -count=1 ./...
python3 -u scripts/verify-compatibility.py
bash scripts/build-go-site.sh
bash scripts/verify-go-site.sh binary "$TMPDIR/bookmark" --clients
bash scripts/verify-migration-preflight.sh
bash scripts/verify-migration-transfer.sh
```

补充矩阵也分别实跑。以下脚本各自创建测试站点，不需要手工提供数据库或令牌。

```bash
bash scripts/verify-go-postgres.sh
python3 -u scripts/verify-go-profile.py
bash scripts/verify-bookmark-tree.sh
bash scripts/verify-bookmark-extras.sh
bash scripts/verify-site-icons.sh
for target in --java 16-alpine 17-alpine 18; do
  bash scripts/verify-sync-pairing.sh "$target"
done
```

测试使用回环随机端口、一次性账号、独立容器和上传目录。集成站点使用 Compose 副本、随机项目名、测试凭据以及显式空环境文件。命令退出后清理本次站点。不要把脚本中的地址换成线上站点。跨库步骤只在临时源码副本嵌入网页版版本号 2.0.0，另造 2.0.1 反例。集成网页及下载包验证沿用 1.6.0 / 1.2.0 开发版本。

## 接口证据

[对照入口](../scripts/verify-compatibility.py)从 Java Controller、permissions.yml 和 Go 分发代码清点方法、路径及身份，再用同一组测试针对两种实现执行请求。[回环代理](../scripts/compatibility-coverage.mjs)汇总实际经过的路由和业务码，不输出请求参数、响应数据或令牌。漏掉任一成功路径、身份拒绝或两端业务码集合不一致都会导致失败。命令末尾逐项输出对应集合。集合只表示本轮输入观察到的结果，具体字段、中文错误和写后状态由测试断言校验。

所有路径省略 `/bookmark/api`。表内身份为最低权限，登录使用 `jwt-token`。普通业务响应 HTTP 200，成功 1，一般错误 0，未登录 -1，表单错误 -2，无权限 -3。检查 `code/message/data` 的键和显式 null，Java Jackson 实测覆盖 YAML 的空值设置。Java Long 如毫秒时间、总数保持字符串；书签 ID、版本等按各接口实测类型比较。动态 ID 从返回值引用，令牌以可登录、独立退出和撤销验证，时间以类型、精度、时效或回执原值验证。另测错误动词、HEAD、OPTIONS、CORS 和损坏 JSON。

### 账号、配置与个人数据

对应 [HTTP 契约](../internal/api/contract_test.go)、[账号](../internal/api/accounts_test.go)、[个人资料](../scripts/verify-go-profile.py) 和对照入口的本地 SMTP、OAuth 场景。测试证书仅用于隔离进程，HTTPS CONNECT 在回环终止，邮件仅解析到内存。两端都用同一个 GitHub 身份登录两次，并核验邮箱链接、验证码一次消费和重置后会话失效。背景图片由本地 HTTP 替身提供。

| 方法和路径 | 身份 | 输入和验证 |
|---|---|---|
| GET /common/config/global | 公开 | 站点配置、插件版本、背景、GitHub ID 和代理标志 |
| PUT /user | 公开 | username/email/password，大小写重复与格式，令牌读本人和默认搜索引擎 |
| POST /user/login | 公开 | str/password，用户名或邮箱，连续输错锁定与禁用拒绝 |
| GET /user/authCode | 公开 | email，捕获六位验证码用于重置 |
| POST /user/resetPassword | 公开 | email/password/authCode，错误、重放、旧会话失效及新密码登录 |
| POST /user/oAuthLogin | 公开 | type/code，不支持类型，重复授权读 githubId、noPassword |
| GET /baseInfo/verifyEmail | 公开 | secret，成功后邮箱可读，重放返回链接失效 |
| GET /user/loginStatus | 登录 | 有效会话返回 null，无效或撤销会话被拒 |
| POST /user/pluginSession | 登录 | 新会话独立于网页，分别退出后检查状态 |
| POST /user/logout | 登录 | 退出令牌立即失效，重启后仍失效 |
| GET /user/currentUserInfo | 登录 | 14 个字段、权限、凭据状态和日期格式 |
| POST /user/checkPassword | 登录 | password，错误提示和 32 字符凭证 |
| POST /user/icon | 登录 | multipart file，格式、空文件、200 KiB 边界，读回头像路径 |
| POST /baseInfo/password | 登录 | oldPassword/password，旧密码错误及改后新旧密码登录 |
| POST /baseInfo/username | 登录 | username，格式、重复与改名后登录，忽略伪造 userId |
| POST /baseInfo/email | 登录 | oldPassword/email，重复邮箱拒绝，收取链接后核对资料 |
| POST /baseInfo/updateSearchEngine | 登录 | defaultSearchEngine，非法值拒绝，旧入口切换默认项 |
| GET /searchEngine/list | 登录 | 初始三项、顺序及整数 checked，重启读回 |
| POST /searchEngine/insert | 登录 | name/url/icon，校验 %s、协议、长度和真实归属 |
| POST /searchEngine/edit | 登录 | id 及新名称，跨账号拒绝，列表读回 |
| POST /searchEngine/setChecked | 登录 | id，并发切换后只保留一个默认项 |
| POST /searchEngine/delete | 登录 | id，默认项及跨账号拒绝，列表确认删除 |
| PUT /feedback | 登录 | type/content，空内容和错误类型，数据库核对归属、删号后解除关联 |
| GET /announce/user | 登录 | status，未读、已读、过期与未来公告，readDate 为字符串 |
| POST /announce/user/read | 登录 | notifyAnnounceId，错误参数，已读只影响操作人 |

### 管理与运维

对应[同组管理请求](../internal/api/manage_test.go)和 [Go 数据库补充验证](../internal/api/manage_postgres_test.go)。双端共用测试站点内的管理账号和普通账号角色，各自登录。

| 方法和路径 | 身份 | 输入和验证 |
|---|---|---|
| GET /user/manage/page | 管理员 | pageNum/pageSize/keyword，分页缺参、转义、大小写、total 与 list |
| GET /user/manage/detail | 管理员 | userId，书签数、重命名和删除后不存在 |
| PUT /user/manage | 管理员 | username/email/password，重复、格式、忽略伪造权限和禁用字段 |
| POST /user/manage | 管理员 | userId/username/email，重复拒绝、详情读回 |
| POST /user/manage/admin | 管理员 | userId/isAdmin，升降后用同一令牌查详情，保护最后管理员 |
| POST /user/manage/status | 管理员 | userId/status，非法状态、禁用阻断两会话和登录、重新启用 |
| POST /user/manage/resetPassword | 管理员 | userId/password，格式、旧会话失效和新密码登录 |
| DELETE /user/manage | 管理员 | userId，最后管理员保护、删后详情及登录状态 |
| POST /user/updateAllUserIcon | 管理员 | 提交全站任务，Go 补测任务及缺图替换 |
| POST /user/dealAllUserBookmark | 管理员 | delete 两值，对照空结果，Go 另测问题路径和清理 |
| POST /bookmark/allPinyinCreate | 管理员 | 重建，核对有书签和空账号版本各加一 |

### 书签与同步

对应[树](../scripts/verify-bookmark-tree.mjs)、[导入和 Pin](../scripts/verify-bookmark-extras.mjs)、[同步](../scripts/verify-sync-pairing.mjs)及[浏览器检索](../scripts/verify-bookmark-browser.mjs)。同步配对键为 pairId/profileUuid，配对范围使用 chromeRootId/appRootBookmarkId，提交时带操作 ID 和相应的修订号或指纹。

| 方法和路径 | 身份 | 输入和验证 |
|---|---|---|
| GET /home/pin | 公开 | 匿名空数组，登录后本人 Pin 和常用书签 |
| PUT /home/pin | 登录 | bookmarkId，目录、重复、跨账号和 20 条上限，排序及时间 |
| DELETE /home/pin | 登录 | id，其他账号删除无效，本人删除后重读 |
| GET /user/version | 登录 | 与快照版本对照，失败和访问不改变版本 |
| GET /bookmark/currentUser | 登录 | 路径分组、空树及省略业务内容的显式 null |
| GET /bookmark/currentUser/path | 登录 | path 缺省与空串，返回直接子节点 |
| GET /bookmark/currentUser/snapshot | 登录 | userId/version/treeData 一致，Go 另测并发快照 |
| PUT /bookmark | 登录 | name/type/path/url，新增、无效路径与跨账号，读 ID 和检索键 |
| POST /bookmark/updateOne | 登录 | bookmarkId/type/name/url 和 detail，部分编辑、错误归属，检索键更新 |
| POST /bookmark/moveNode | 登录 | bookmarkId/sourcePath/targetPath/sort，排序、子树迁移、循环拒绝 |
| POST /bookmark/batchDelete | 登录 | pathList/bookmarkIdList，失败无部分删除，成功核对后代、Pin 和同步 |
| POST /bookmark/uploadBookmarkFile | 登录 | multipart file/path，HTML、OneEnv、空文件、编码、截断、重复、跨账号，快照读回 |
| POST /bookmark/visitNum | 登录 | id，重复访问与跨账号访问后核对排名 |
| GET /bookmark/user/popular | 登录 | 排序、最多 10 条、字段和账号隔离 |
| POST /bookmark/updateCurrentUserIcon | 登录 | 本人刷新，空树保持，Go 浏览器补测版本和图标变化 |
| POST /bookmark/dealBadBookmark | 登录 | delete=false 检查个人问题路径 |
| POST /bookmark/sync/merge | 登录 | 配对键、根与 chromeTree，重复 ID、重叠、越界、同名映射 |
| POST /bookmark/sync/overwrite/preview | 登录 | direction、两端树，删除数、其他配对、无写入 |
| POST /bookmark/sync/overwrite/confirm | 登录 | fingerprint/operationId，过期返回 stale，重放不重复写 |
| POST /bookmark/sync/overwrite/finalize | 登录 | confirmationId/finalizeOperationId/tree，映射不符、并发变化、重新预览 |
| GET /bookmark/sync/state | 登录 | 配对键及可选 operationId，当前树与历史回执分开比较 |
| POST /bookmark/sync/apply | 登录 | operationId/revision/tree，空树参数、过期写、移动、丢包重放、版本 |
| DELETE /bookmark/sync/unpair | 登录 | 配对键，错误归属拒绝，解绑后查不到配对且两端内容保留 |

## 浏览器与插件

[集成程序验证](../scripts/verify-go-site.sh)在重启前后检查网页直达、静态资源、双版本来源、挂载文件、头像和会话。下载 ZIP 内的 manifest、配置、content 和 popup 脚本与同源打包结果逐字节对比。[真实插件验证](../scripts/verify-plugin-clients.mjs)使用两个隔离 Chrome 配置。固定域名只在测试浏览器中解析到本机 TLS 转发器，其他外部域名解析失败。转发器只连接临时 Go 站点。

| 客户端 | 实跑路径与结果 |
|---|---|
| 旧插件 1.0 | 原样解包 Git 标签。打开真实工具栏弹窗，读取全局配置的最新版本 1.2.0 和下载地址。登录页经 /manage/sso/auth 的 setToken、setTokenOk 授权，重新打开弹窗显示退出。收藏经 content、/noHead/addBookmark iframe、getBookmarkData、addBookmarkAction、保存及关闭后，网页树与刷新均可见。新标签入口页跳转到站点首页。旧 popup 内置显示 0.1.2，扩展身份按原 manifest 的 1.0 认定。 |
| 本站 ZIP 1.2.0 | 从测试站下载、解压，打开工具栏弹窗，核对静态版本入口和下载链接。网页登录并独立授权后，收藏草稿窗口保存，网页树刷新读回。真实侧栏从弹窗打开，按 xbsc 检索“新版收藏”并打开。通过 options 页及原生书签 API 实跑同步。 |
| 集成网页 | 树页新增、改名、删除目录，刷新读回收藏。用户页检查总数、详情和日期，运维页检查问题路径、全量重建及提交图标更新。 |
| Firefox | 两端使用现有网页 store、HTTP 客户端、检索及导出函数，验证全 URL 尾部、路径、多词、拼音、首字母、精确与部分命中排序、编辑移动、IndexedDB 恢复、跨页刷新、HTML 回导。Go 18 上加载真实 Vue 入口，先显示 32px 地球（布局 16px），再启用本地 Apple Touch Icon 并刷新，确认图标、版本及缓存改变。 |

**自动化边界**　无头 Chrome 不能直接操作系统原生右键菜单。测试找到并确认服务工作线程中实际注册的监听函数，以受控标签信息触发，后续走原插件。未验证操作系统菜单绘制、手工安装与权限提示点击。本站 ZIP 测试先用空白清单在临时配置预授 bookmarks，再重新解压原 ZIP 并核对原清单与运行中的可选权限。没有修改运行测试的网页或插件。独立的 verify-sync-pairing.sh 另外使用预授权打包副本。旧版没有侧栏和同步，未为它补造这些功能。

[共享同步场景](../scripts/sync-extension-scenario.mjs)在 Java、Go 的独立测试站及 Go 下载包上执行。合并匹配同名目录并对齐顺序，双向覆盖分别核对删除数，覆盖应用侧提示另一个配对浏览器。取消保持原树，确认过期需再次预览。断开插件令牌后分别修改原生书签和服务端，重新登录保持 pairId。不同字段合并，同字段最后提交生效，删除胜过编辑和移动，配对范围外节点不变。代理在 apply 已提交后丢弃响应，离线期间再改服务端标题，重连只保留一个节点和最新标题，解绑保留两端内容。两个端点为原生书签和服务端，其他浏览器影响由第二个 profileUuid 构造。

## 迁移和故障恢复

[预检](../scripts/verify-migration-preflight.sh)与[实际转移](../scripts/verify-migration-transfer.sh)使用不同临时库。MySQL 8.0 由原 Java 应用或其 Flyway 资源建立 V33。先让 Java 创建原配对、提交同步并保存回执，再停应用、准备异常引用及文件样本。使用仅有 SELECT 的源账号迁移，完整转移前后及重启后比较无注释源库 dump。每个目标另复制上传目录，使用原公开路径下载并与源 PNG、ICO 逐字节比较，私有文件返回 404。

| 目标实测 | 空库安装与重启 | V33 迁移、启动和再次启动 | 样本证据 |
|---|---|---|---|
| PostgreSQL 15.20 | 拒绝启动 | 预检和转移拒绝 | 未创建 site_state |
| 16.16 | 通过 | 通过 | 恢复目录 ID 601、602，新增书签 603 |
| 17.12 | 通过 | 通过 | 恢复目录 ID 601、602，新增书签 603 |
| 18.7 | 通过 | 通过 | 增加历史 Pin 引用 ID 800，恢复目录 801、802，新增书签 803 |

- 每版用不同数据库分别安装和迁移。空库只初始化一个 admin，改初始化密码重启后仍可用原密码。普通启动不提供源库密码。迁移后仍能用 Java 凭据登录，禁用管理员无法登录，最后一个有效管理员不能撤销，新增用户 ID 为 81。
- 每版恢复 4 条记录、新增 2 个目录。原子树 101 → 102 保留，102 的排序 3、访问数 88、图标路径和重建的 shuqian 检索键均可核对。账号 1 的树中没有账号 3 的 104。核对个人引擎、公告已读时间、匿名反馈、OAuth 身份、业务配置、版本及 ready 状态。
- 16、17 的 Pin 源 3、导入 2、跳过 1。18 的 Pin 源 4、导入 2、跳过 2。每版跳过 5 条失效同步映射，报告明确计数。保留已接受操作及结果，重登录后对照原 state，重发同一 apply，确认 replayed、原回执、当前版本和完整快照均符合预期，重启后再做一次。
- 原网页及独立插件令牌均返回 -1。Java 开发配置实际签发的验证码和按 V33 Redis 格式预置的未消费邮箱链接仍留在隔离 Redis，但 Go 拒绝使用，待验证邮箱被清空。真实邮件内容解析在上述独立 SMTP 场景验证。
- 拒绝 2.0.1、V32、V34、失败及无法判定或缺行的 Flyway 历史、错误连接凭据、非空目标、完成后重复转移。预检支持 V1 baseline。原非空目标的哨兵数据保留。报告校验退出码、关键字和凭据脱敏。
- 在 16 注入无可登录管理员、非法状态、重复登录身份或 GitHub ID、坏凭据、跨账号路径与映射、残缺回执，验证失败不暴露业务表。阻塞真实 COPY 并强制终止迁移进程，核对并发启动与转移拒绝、事务回滚、残留 importing 状态拒绝启动和原地重试。保留失败目标，另建空库从同一源重新转移成功。演练没有向实际站点开放写入，正式恢复步骤见[跨库迁移的失败、中断与重试](go-development.md#失败中断与重试)。

## 差异和适用范围

- Java 上传控制器使用无方法限制的 RequestMapping。实测携带有效 jwt-token、multipart file/path 时，GET、DELETE、PATCH、PUT 和 POST 均能写入并改变版本。现有网页只使用 POST，插件没有其他上传调用。Go 对前四种方法返回 HTTP 404，逐次比较快照确认树和版本未变。自定义脚本应使用已认证的 **POST /bookmark/api/bookmark/uploadBookmarkFile**，根目录传空字符串 path。未将旧权限表遗留动词列为客户端接口。
- Java 本人资料返回密码哈希，Go 的 password 固定为空串，以 noPassword 判断设置状态。实测配置本地 OAuth 代理后 Java 的 proxyExist 仍为 false，Go 为 true，未配置时两端均为 false。Go 对禁用、撤销和重置的失效持久化，重新启用不会恢复被撤销的会话。
- “重庆银行音乐”在 Java 为 chongqingyinhangyinyue / cqyhyy，在 Go 为 zhongqingyinxingyinle / zqyxyl。只对此多音字样本分开断言，其余检索结果和排序使用相同断言。
- Java 缺图返回空串且忽略 HTML ICON。Go 返回内置地球，允许安全位图导入，异步补图。图标格式、内网策略、重定向、超时、超限和坏图由 [Go 图标测试](../internal/siteicons/fetch_test.go)及隔离数据库脚本验证。Java 的访问计数异步更新，Go 原子更新，同分按 ID 排序。列表仍按旧协议返回 visitNum 为 0。
- Go 清理移出范围的同步映射、级联处理删除根目录，迁移对已删除对象的失效引用跳过并报告。孤立子树按 ADR-0013 恢复。跨账号冲突必须中止，不能按失效引用处理。
- 未连接外部邮件、GitHub、真实站点或用户浏览器目录，未验证真实供应商可用性、生产数据分布、PostgreSQL 19 及以上、生产回切或双架构镜像。本轮集成测试针对独立二进制，镜像发布验证另行执行。
