# Sync 三文件与独立目标验证验收

后续默认令牌精简见 [Sync 单事件令牌验收](sync-token-simplification-20261211.md)。下文保留 `931bb9e` 的历史验收；其中 provider 独立覆盖示例已经从当前页面移除，HTTP 令牌与 YAML 引用移入默认折叠的可选说明，三个默认文件仍完整可复制。

接续 `b5097a6`，其 Relay 运行候选仍为 `f73cbf23e727cf1e13d7664b40b5b1753b418238`。本次只修改中英文 Sync 网页指南、相关验收脚本和本报告，没有修改 Relay、Sync 后端、安装器或发行包。既有 dirty 清单见 [dirty-before.log](evidence/sync-files-20261211/dirty-before.log)。

本地预览保留在 **http://127.0.0.1:4174/#sync**，使用原 HTTP 服务（PID 62557），未新建临时预览服务。页面继续引用 `xfer-sync:1.3.2-local.20261210.1`，实际本地 Docker image ID 为 `sha256:c4ddc36a47507feeb4f885a49b5d91659549a000acaede212c2b31c51b77e236`，镜像 label revision 为 `d60916f5ab776af51df40f2b8e6ce0ec4b0afa15`，见 [candidate-image.log](evidence/sync-files-20261211/candidate-image.log)。本次网页改动不重建镜像，也不改这些版本标识。

## 用户路径与配置边界

第二步明确要求在同一个 `xfer-sync-local` 目录分别保存 `.env`、`config.yaml`、`compose.yaml`。三份均独立、完整复制；可选变量和字段默认注释，保留只替换 `HUB_TOKEN` 即可启动的最小场景。Registry 主机名和策略 PREFIX 在真实复制前仍需按获授权环境修改，最小启动不代表云端读写已验证。

可选项直接放进完整文件内，按说明同时启用 YAML 引用和 `.env` 值，不另给会覆盖整份配置的局部文件。页面解释 Compose 插值、容器 env_file、应用固定名称及 YAML 引用之间的区别，并保留默认关闭的原生 details 展示操作说明。沿用原深色/绿色排版和复制组件，没有修改全站 CSS、复制逻辑或 Relay 内容。

`REGISTRY_SYNC_IMAGE` 是 Compose 插值，不是应用开关。`env_file: .env` 将变量交给容器；应用不会自行加载 `.env`，YAML 也不进行任意文本插值。`REGISTRY_SYNC_CONFIG` 由 Compose 的 `environment` 固定为挂载路径，优先于 `.env` 同名值，所以没有在 `.env` 再提供一个不起作用的修改项。变量名称可通过 `*_ENV` 引用自定义，下面的 token/account 名称只是本指南选择的引用名。

## 变量覆盖依据

行号对应本次未改动的配置真源；“按需必填”表示启用对应 YAML 功能后必须提供，不是默认启动必填。所有页面密钥均为占位值。

| 变量 | 必填/可选及启用条件 | 应用字段或 Compose 来源 |
| --- | --- | --- |
| `REGISTRY_SYNC_IMAGE` | Compose 必填，默认已填当前本地候选；发布镜像需按其文档替换 | `apps/sync/deploy/compose.yaml:3`；页面 compose `image: ${REGISTRY_SYNC_IMAGE:?...}` |
| `REGISTRY_SYNC_CONFIG` | 固定名称，可选；应用默认 `config.yaml`，本部署由 Compose 固定为 `/etc/registry-sync/config.yaml` | `apps/sync/cmd/registry-sync/main.go:70`；`deploy/compose.yaml:7` |
| `REGISTRY_SYNC_HEALTH_URL` | 固定名称，可选，仅 healthcheck；默认 `http://127.0.0.1:8080/health/ready` | `apps/sync/cmd/registry-sync/main.go:55` |
| `HUB_TOKEN` | 本最小示例必填，Harbor 事件认证；不是 Registry 登录密码 | `SOURCES[].WEBHOOK_TOKEN_ENV`，`internal/config/types.go:68`；provider 继承 `:79`；校验 `load.go:232` |
| `HARBOR_TOKEN` | 可选，启用 Harbor provider 的 `WEBHOOK_TOKEN_ENV` 覆盖时必填；否则继承 source token | `SOURCES[].PROVIDERS[].WEBHOOK_TOKEN_ENV`，`types.go:74`；`load.go:94` |
| `ZOT_TOKEN` | 可选，启用 Zot provider 且选择独立覆盖时必填；删除覆盖可继承 `HUB_TOKEN` | 同上；Zot `EVENT_SOURCE`/`EVENT_TYPE_PREFIX` 是 YAML 字段，不是 env 开关 |
| `HUB_USERNAME` | 私有源登录按需必填，与密码成对；只授予源读取权限 | `SOURCES[].USERNAME_ENV`；`types.go:52`、`load.go:411`、`internal/service/registry.go:115` |
| `HUB_PASSWORD` | 同上，与用户名成对 | `SOURCES[].PASSWORD_ENV`；`types.go:53`、`load.go:415` |
| `ACR_USERNAME` | 私有 ACR 目标按需必填，与密码成对；目标命名空间写权限 | `TARGETS[id=acr].USERNAME_ENV`，共享 Registry 类型/loader，`types.go:97` |
| `ACR_PASSWORD` | 同上，与用户名成对 | `TARGETS[id=acr].PASSWORD_ENV`，`load.go:415` |
| `TCR_USERNAME` | 私有 TCR 目标按需必填，与密码成对；目标命名空间写权限 | `TARGETS[id=tcr].USERNAME_ENV`，`load.go:411` |
| `TCR_PASSWORD` | 同上，与用户名成对 | `TARGETS[id=tcr].PASSWORD_ENV`，`load.go:415` |
| `ADMIN_TOKEN` | 可选；仅启用 `HTTP.ADMIN_TOKEN_ENV` 才需填，填 env 本身不注册管理身份 | `types.go:19`、`load.go:192`、`internal/httpapi/http.go:145` |
| `METRICS_TOKEN` | 可选；仅启用 `HTTP.METRICS_TOKEN_ENV` 才需填，省略路由返回 404 | `types.go:18`、`load.go:187`、`httpapi/http.go:159` |
| `NOVA_STACK_API_TOKEN` | 可选；启用 `HTTP.API_CLIENTS[]` 后必填，样例仅授权 `tasks:read`；也可独立授予 `tasks:retry` | `types.go:29`、`load.go:258`；路由条件 `httpapi/http.go:145` |
| `FEISHU_WEBHOOK_URL` | 飞书 CHANNELS 渠道启用后必填 HTTPS URL；策略需引用其 ID 才有对应通知 | `CHANNELS[].WEBHOOK_ENV`，`types.go:103`、`load.go:318`、`internal/notify/notify.go:73`；`POLICIES[].NOTIFY` |
| `FEISHU_SIGNING_SECRET` | 飞书开启签名校验时按需必填；未开启时省略整个 `SIGNING_SECRET_ENV` 字段，不能留空引用 | `types.go:104`、`load.go:326`、`notify/notify.go:74` |
| `DINGTALK_WEBHOOK_URL` | 钉钉 CHANNELS 渠道启用后必填 HTTPS URL；策略需引用该渠道 | `CHANNELS[].WEBHOOK_ENV`，`load.go:318` |
| `DINGTALK_SIGNING_SECRET` | 钉钉渠道启用后必填签名密钥，不能省略字段 | `CHANNELS[].SIGNING_SECRET_ENV`，`load.go:326` |

端口、存储路径、WORKERS、RECONCILE、Registry host/CA/认证存储主机白名单、策略映射、通知 STYLE/FORMAT/LANGUAGE/TIMEZONE/SOURCE_URLS/TARGET_URLS 都是 YAML 字段，未发明对应 env 开关。字段真源为 `internal/config/types.go:16`、`:34`、`:49`、`:100`、`:112`；通知默认值及链接验证见 `internal/config/notification.go:34`。本清单针对应用显式配置与本部署 Compose；Docker CLI 自身配置、标准 Go 运行时和标准库代理/证书环境变量不被当作 Sync 功能开关。

所有启用的 admin、metrics、独立客户端及不同 source 的 bearer token 值必须互异；同一 source 的两个 provider 可以共享其事件 token，见 `load.go:171`。私有 Registry 仍用各自读写账号，通知用各自 URL/签名密钥，不复用管理密钥。仅填 `.env` 不会启用对应路由；配置了引用而变量缺失、为空或格式非法时仍失败。API_CLIENTS 权限覆盖全实例，不提供仓库级隔离；admin 关闭不取消独立客户端。

已阅读 `apps/sync/CHANGELOG.md`、`docs/configuration.md`、`docs/public-api.md`、`docs/public-deployment.md` 与当前 Compose。旧公开 `registry-sync:1.3.1` 仍要求管理、metrics 完整鉴权，继续保留页面旧版兼容链接；新名称公开标签仍只是待替换的发布版本占位，未宣称可匿名拉取或已经发布。

## 两个验证块

“验证 TCR”和“验证 ACR”均为单独可复制的 subshell，块内设置完整源/目标 `image:tag`，分别登录 Hub 与当前目标，彼此不依赖 shell 变量、另一云登录或凭据。私有源必须保留 Hub 登录；仅已获准匿名读的源才可删除该行。终端登录与 Sync 容器的 YAML 引用明确区分。

两个块使用已有 Docker buildx，读取 `imagetools inspect --format '{{.Manifest.Digest}}'` 的顶层 descriptor，先验证完整 SHA256 格式，再做精确字符串相等比较。`set -eu` 使登录、读取、格式校验失败立即非零退出；相等输出 PASS/退出 0，不相等输出 FAIL/退出 1。没有解析多条 `RepoDigests`，没有从平台 manifest 列表截取某项，也没有把人工观察的输出当成自动比较。

相同 digest 表示两次查询指向相同顶层 manifest/index 字节，并不证明所有平台可运行、镜像可信或本次复制由 Sync 完成；需要另外确认目标任务成功。多架构须 index 对 index；平台清单、单平台 manifest 与顶层 index 不能混比。标签变化、目标格式转换或多架构不支持可能使检查失败，页面均有说明。`202 accepted` 只证明入队。

## 实际命令与结果

| 命令 | 实际退出 | 证据/覆盖 |
| --- | --- | --- |
| `node --check apps/web/src/main.js` | 0 | [javascript-syntax.log](evidence/sync-files-20261211/javascript-syntax.log) |
| `python3 -m py_compile apps/web/scripts/test-sync-guide.py apps/web/scripts/test-sync-files.py apps/web/scripts/test-sync-digests.py` | 0 | [python-syntax.log](evidence/sync-files-20261211/python-syntax.log) |
| `npm --prefix apps/web run build -- --emptyOutDir false` | 0 | [web-build.log](evidence/sync-files-20261211/web-build.log)，不运行打包/安装器渲染，不删除旧 assets |
| `aistd doctor --dir .` | 0 | [doctor.log](evidence/sync-files-20261211/doctor.log)，仅验证固定标准快照，不替代功能/视觉验收 |
| `python3 apps/web/scripts/test-sync-files.py 206d62a7-77f0-4173-abd5-42c651ad6985 docs/evidence/sync-files-20261211` | 1，最后一组被环境保护打断 | [browser-composing-attempt.log](evidence/sync-files-20261211/browser-composing-attempt.log)：中文两个宽度、英文 1440 均通过，英文 390 的 focus 被 `browser_user_composing` 拒绝，未发送键盘输入 |
| `python3 apps/web/scripts/test-sync-files.py 206d62a7-77f0-4173-abd5-42c651ad6985 docs/evidence/sync-files-20261211 en:390` | 0 | [browser-resume.log](evidence/sync-files-20261211/browser-resume.log)：仅恢复最后一组；合计中英 × 1440/390、真实 Enter 激活复制 + pbpaste 逐字比较共 20 次，标题、说明、小屏键盘滚动、无页面溢出、console 无错误 |
| `python3 apps/web/scripts/test-sync-guide.py 206d62a7-77f0-4173-abd5-42c651ad6985 docs/evidence/sync-files-20261211/copied-blocks.json` | 0 | [sync-guide.log](evidence/sync-files-20261211/sync-guide.log)，实际复制文件、候选 check、隔离启动、healthy、live/ready 与可选功能 |
| `python3 apps/web/scripts/test-sync-digests.py docs/evidence/sync-files-20261211/copied-blocks.json docs/evidence/sync-files-20261211` | 0 | [digests.log](evidence/sync-files-20261211/digests.log)，真实本地 Docker/buildx/Zot，两块分别四种正反场景 |
| 比较本次开始记录的全部 82 个 dist/预览发行与安装器文件 SHA256 | 0 | [preserved-assets.log](evidence/sync-files-20261211/preserved-assets.log)、[asset-hashes-before.json](evidence/sync-files-20261211/asset-hashes-before.json) |
| HTTP 下载既有固定 `.3`、Sync 归档/校验文件及预览安装器并比对基线 SHA256 | 0 | [preserved-http.log](evidence/sync-files-20261211/preserved-http.log) |

浏览器验收从 DOM 读取预期字节，用真实键盘激活原有复制按钮，以系统 `pbpaste` 取得实际文本并持久化；再由 [copied-blocks.json](evidence/sync-files-20261211/copied-blocks.json) 交给运行验收，不从 JS 源代码重造配置。中英与两个宽度中的五块字节完全相同，代码注释用英语，页面操作说明和标签分别翻译。小屏代码保留横向滚动，不造成整个页面溢出。

文本运行日志入库时统一为 LF 并去掉终端输出的行尾空格；命令、退出码和诊断内容不变。实际复制文件及 copied-blocks.json 不进行此类规范化。

Sync 配置启动使用实际当前候选，覆盖加载本地归档/SHA256/docker load、无效下载立即停止、Compose config、check、internal 网络（禁外连）、无宿主端口、命名卷、healthy、`/health/live` 与 `/health/ready` HTTP 200。只填默认 `HUB_TOKEN` 时 metrics/API 均 404；仅在 env 增加三项 HTTP/client 密钥仍 404；取消对应 YAML 注释后 admin/metrics 鉴权生效。独立只读 API client 可在没有 admin 时查询，错误身份 401。还验证了三组 Registry 登录成对要求、两种 provider 覆盖与缺值、admin/事件同值拒绝、飞书/钉钉通知及每项必需引用缺值、飞书省略签名可用、钉钉省略签名拒绝。所有校验用 `check`，没有向机器人发消息。

摘要验收重用项目 `apps/sync/tests/e2e/run.py:multiarch` 的 OCI 测试数据结构，使用已有 Zot 2.1.23 镜像创建三个带 Basic 鉴权的临时仓库、专用网络及随机 `127.0.0.1` 端口。每个块每次都用新的空白 DOCKER_CONFIG，复用已安装 buildx 插件，交互输入纯测试用户名/密码；断言登录配置中只有源和当前目标两个端点。只替换复制块中的两个域名为本地端点，其余比较逻辑保持逐字相同，不使用另一云登录。

| 每块独立场景（TCR/ACR 都执行） | 实际退出 | 结果 |
| --- | --- | --- |
| 相同 amd64+arm64 顶层 index | 0 | PASS，相同 `sha256:f8c901804476dade9db49eb910ae472c5c595baa930316d8392f37793d8f3ff7` |
| 不同 index | 1 | FAIL，目标 `sha256:241e44d8ef14afa08ebf04d098d1e466fdeb0ca8b7726729744e0755409c28f0` |
| source index 对相同内容的 amd64 子 manifest | 1 | FAIL，目标子 manifest `sha256:6a660085d76fd1ecff2c173a44a612ba17836bd81238c494acbcfa540c35963f` |
| 相同单平台 manifest | 0 | PASS，相同 `sha256:29f78bebf3d4abfb65b94721ce762073fe7b269d6930fc04e81b44bbc8d931b8` |

每个实际块的完整命令、摘要、PASS/FAIL 与退出码保存在 `tcr-{equal-index,different-index,child-vs-index,equal-manifest}.log` 和 `acr-{...}.log`。初次 internal 网络无法发布宿主端口，见 [digests-internal-attempt.log](evidence/sync-files-20261211/digests-internal-attempt.log)；改用独立 bridge/loopback。首次空白 DOCKER_CONFIG 隐藏了用户目录安装的 buildx 插件，见 [digests-plugin-attempt.log](evidence/sync-files-20261211/digests-plugin-attempt.log)，随后只复用插件路径，没有导入实际登录配置。两个尝试均清理了自身资源，未更改产品命令以绕过错误。

## 截图与保留项

截图在 [evidence/sync-files-20261211](evidence/sync-files-20261211)，`{zh,en}-{1440,390}-{files-heading,sync-env,sync-config,sync-compose,sync-verify-tcr,sync-verify-acr,options}.png`。示例：[中文第二步 390](evidence/sync-files-20261211/zh-390-files-heading.png)、[英文 Compose 1440](evidence/sync-files-20261211/en-1440-sync-compose.png)、[英文 TCR 390](evidence/sync-files-20261211/en-390-sync-verify-tcr.png)。

dist 既有安装器、全部已存在版本包、latest 包、Sync 固定归档最终保持原字节；只刷新本地预览页面/index 与增加新带哈希 JS，不覆盖固定包，不删除旧 assets，不把 dist dirty 纳入本次提交。Vite 的 publicDir 复制曾将 dist/install.sh 换为源码中的默认模板，首次资产复核捕获到该差异；从始终与基线哈希相同的现有 4174 预览安装器恢复后，全部 82 项再次通过，见 [preservation-attempt.log](evidence/sync-files-20261211/preservation-attempt.log)。没有执行安装器渲染或发行包重建。所有临时 Docker 容器、网络和命名卷均仅按本次随机项目名删除。

本次没有 push、deploy、真实云凭据读取、真实云 Registry 写入或实际群通知。专用 OCI 验证网络使用 bridge 以供宿主 buildx 访问；所有请求端点与登录状态均为本机 loopback 测试资源，不能冒充云端证据。没有验证真实 ACR/TCR 账号/配额/路径限制、Hub 远端 Webhook 可达性、多平台实际 pull/run、公开新镜像标签匿名拉取，也没有运行全量后端测试。

### Modern Web Guidance

- **`html`**：我将扩展说明沿用原生 details，把 summary 保持为首个子节点，并沿用带名称、可键盘滚动的代码区域（“place `<summary>` as the *first* child of `<details>`”）。
- **`copy-button`**：我复用原有 command/commandfor、单一复制函数与可见状态反馈，新增块也通过实际键盘和剪贴板验收，没有为每个文件增加重复监听（“Put the copy logic in one function so the native and fallback paths share it.”）。

采用 frontend-skill 的克制工具文案和现有视觉系统；遵守 ponytail，未新增依赖、复制抽象、后端开关或额外功能。上述未验证项保留为验收边界。
