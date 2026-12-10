# Xfer 本地候选交付记录

状态：本地实现与运行自检已完成；等待协调者安排独立安全审查。本记录不代表公网发布或生产部署。

后续独立审查发现 `.2` 恢复发布未重新校验保留 payload，原自检未覆盖此缺陷；本记录的历史通过结果不代表该分支安全。修复已使用新的 `.3` 固定包，当前源码、制品和复验入口见[恢复完整性修复报告](sftp-recovery-fix-20261210.md)；旧 `.2` 制品保留且不再作为默认下载。

## 冻结范围与保留入口

- 工作区：`/Users/macadmin/orca/workspaces/xfer/xfer-install-copy-fix`，分支 `fix/xfer-first-use-zh`。
- 源码冻结：`6b588b8c3045e4c53acdfe6132df29d7ead6ec2c`；后续提交仅用于证据与报告。
- Relay 四平台包的源码：`9134e6d74fc300e86f765a7e95f601194e9e5005`，版本 `0.1.0-local.20261210.2`。冻结后 `apps/relay` 与此提交无差异，已用空的 `relay-source-drift.diff` 记录核对结果。
- Sync 镜像运行代码：`d60916f5ab776af51df40f2b8e6ce0ec4b0afa15`，标签 `xfer-sync:1.3.2-local.20261210.1`，image ID `sha256:c4ddc36a47507feeb4f885a49b5d91659549a000acaede212c2b31c51b77e236`。冻结后的 Sync 内部代码、入口、依赖和 Dockerfile 与此提交无差异，变化仅在验收脚本等文件。
- 主预览：**http://127.0.0.1:4174/**，目录 `/tmp/xfer-bilingual-preview-20261208`，既有 Python PID 62557；既有 4173、5173 服务保持原样。
- Relay 包保存在 `dist/releases/0.1.0-local.20261210.2/`，Sync Docker 镜像归档保存在 `dist/releases/xfer-sync/1.3.2-local.20261210.1/`，均有 HTTP 副本与 SHA256 文件。
- 保留暂停记录 `xfer-paused-20261210.md`、旧预览备份 `/tmp/xfer-preview-before-local2` 及所有失败日志。未 reset、清理或覆盖他人工作；生成的 dist 文件保留在 dirty 状态，未将其混入源码冻结提交。

## 已交付行为

Relay 安装入口为随站点 origin 生成的一行命令，4174 预览实际显示：

```sh
curl -fsSL http://127.0.0.1:4174/install.sh | sh
```

安装器默认 `~/.local/bin`，内部固定到已经提供的 `.2` 包；平台选择、SHA256、二进制类型和版本核对均在替换旧文件前完成。已有 PATH 不修改启动文件；缺 PATH 时识别默认 Zsh 或 Bash。Bash 同时处理交互 rc 与实际优先使用的登录配置，保留既有 `.profile`，不会通过创建 `.bash_profile` 遮蔽它。未知 Shell、ZDOTDIR、自定义目录或不可安全写入的配置给出实际提示；子进程不声称改变当前父终端 PATH。

SSH 默认 profile 下，两端可从不同本地目录运行 `xfer upload hello.txt` 与 `xfer download hello.txt`，接收落在当前目录，拒绝已有同名文件。服务器配置目录中同时提供权限 0600 的原始文件，使用 SFTP hardlink 原子发布；私有 manifest/payload 保留摘要校验和旧 `put/get` 读取能力。带路径的旧 key 保持旧布局。服务器不支持硬链接或发布失败时不覆盖已有文件，可能保留完整旧布局对象供恢复，不能将 objects 元数据作为缓存删除。

新 Sync 候选默认只需填写 `HUB_TOKEN`。省略 metrics 引用时 `/metrics` 不注册；省略 admin 且无 API 客户端时批次路由不注册，返回普通 HTTP 404。显式引用但密钥缺失或非法仍拒绝启动，已启用功能密钥继续互异。独立 `API_CLIENTS` 在关闭 admin 后保留既有有限权限，不自动产生 admin 身份。Registry 登录仅对应需要它的私有源或目标，不能通过开放匿名写入来减少配置。

网页提供本地 Sync 镜像归档的下载、校验、导入命令，只有命令前序成功才检查镜像架构；保留旧发布 `registry-sync:1.3.1` 的完整鉴权配置。新最简示例没有套用旧发布镜像。

## 恢复时修复的验收问题

| 触发与证据 | 处理 |
| --- | --- |
| 复制提示约 3000ms 后清空，CLI 往返后读取当下文本会误判失败 | 用 MutationObserver 记录真实提示变更，同时仍逐条比较 macOS 实际剪贴板；成功和模拟拒绝均验证 |
| Docker internal 网络返回 `invalid IP:0`，宿主端口无法作为隔离入口 | 测试探针移入同一 internal 网络，去掉所有宿主映射；真实 OCI 上传、事件投递和目标读取均在内部网络完成 |
| 英文 390px 聚焦代码区后默认方向键未稳定横滚 | 为已聚焦、确有横向溢出的代码区补齐左右键处理，保留修饰键与文本选择操作，按钮和导航继续使用原生键盘行为 |
| Orca 在用户输入法组合期间拒绝点击，并明确说明未发送 | 仅对确认未发送的指针操作做有限重试；不绕过保护，不自动重放可能部分执行的键盘组合 |
| Bash 登录终端未必读取 `.bashrc` | 识别首个现存 `.bash_profile` / `.bash_login` / `.profile`，并独立保存交互 rc；实际登录与非登录交互 Shell 均验证 |

## 验证证据与边界

本轮主要证据在 `evidence/candidate-20261210-resume/`；上一轮不可变 CLI 与架构执行证据在 `evidence/candidate-20261210-2/`。

| 验证 | 结果与证据 |
| --- | --- |
| 单行 HTTP 安装，已有 PATH / 新 Bash / 既有 `.profile` / Zsh / 未知 Shell | 五种隔离 HOME 场景通过，父终端缺 PATH 保持不变，新交互与登录 Shell 可解析 xfer；`path-http.log` |
| 安装、升级、回退、损坏包、缺校验、非 Xfer 目标、符号链接、版本不匹配、未知平台 | `installer-check-final.log` 通过；旧二进制与配置保护断言仍保留 |
| 四平台 HTTP、SHA256、release.json、文件类型、Go 元数据 | `release-final.log` 通过，Darwin amd64 再次执行自动安装、version 与 doctor |
| 已安装 `.2` 的两个客户端目录、文件名收发、服务器原始文件、摘要、同名拒绝 | 上一轮 `relay-installed.log` 通过；SFTP、CLI race 为 `relay-race.log`，运行代码未改变 |
| 路径穿越、根/父/文件 symlink、篡改、SIGINT、30 秒无进展超时、重试与旧布局 | 上一轮真实 SSH 握手和隔离 SFTP 子系统通过，不是 OpenSSH 平台部署；完整脚本在 `apps/relay/scripts/test-first-use.py` |
| Linux amd64 | 既有 x86_64 VM 容器中原生 HTTP 安装、version、doctor 通过；上一轮 `linux.log` |
| Linux arm64 | 既有 binfmt 仿真下执行与 HTTP 安装通过；不是 ARM 硬件验证 |
| Darwin arm64 | 包类型和下载校验通过，Intel Mac 实际 CPU 拒绝后旧二进制保留；未做 ARM Mac 原生执行 |
| Sync 配置与 HTTP 鉴权运行测试 | `sync-auth-race.log` 通过，覆盖分别禁用、显式启用、缺失/重复密钥、API_CLIENTS 无 admin 的权限兼容 |
| 新候选仅 HUB_TOKEN 启动及默认路由 | internal 网络真实服务启动通过；admin/metrics 对无令牌、错误令牌、Webhook 令牌均为 404，Webhook 无/错误令牌为 401；`sync-minimal.log` |
| 真实 Zot 2.1.23 HTTP sink 与复制 | 内部源和目标 Zot 完成真实 OCI manifest/config 上传与复制，目标字节一致；`sync-minimal/summary.json` 与 `commands.log` |
| Harbor 2.14 Default、CloudEvents | 两类 HTTP 样本对真实候选服务返回 202；这是样本重放，不代表本轮真实 Harbor 部署或 UI 验收 |
| 网页原样提取的镜像加载、三个配置文件与 Compose | 下载/校验/docker load、失败下载中止、配置检查、隔离启动 healthy 与 live/ready 通过；`sync-page-guide-final-command.log` |
| 中英桌面 1440×900、移动 390×844 | 四组合全部通过，每组合四平台下载与 19 条真实剪贴板比对、成功/拒绝反馈、键盘、主题与刷新保持；`browser-final-protected.log` 退出 0，控制台无错误 |
| 最终配图提示与两侧截图 | `capture-final.log` 四组合通过，英文无中文残留，文档无横向溢出，安装命令为 origin 单行；保留 24 张主截图及移动图右侧 4 张截图 |

真实 Zot 复制得到的 manifest digest 为 `sha256:9f2a851c03dc222c23e3df6969b6e32b1b332612749e954f226118343480dc93`；对应 config blob 也逐字节一致。隔离网络中仅有本地容器写入，没有真实云仓库数据写入。

## Webhook 文档与示意图

- Harbor 2.14：Projects → public → Webhooks，HTTP，Default 或 CloudEvents，Artifact pushed；目标 `/v1/events/harbor/hub`，Auth Header 为 `Bearer ` 加实际 HUB_TOKEN，保留证书验证。依据 [Harbor 2.14 官方文档](https://goharbor.io/docs/2.14.0/working-with-projects/project-configuration/configure-webhooks/)。
- Zot 2.1.23：`extensions.events` 启用 HTTP sink，地址 `/v1/events/zot/hub`，只设置 `credentials.token`；source 和 typePrefix 与 Sync 对应，JSON 需要填实际令牌，不能假设展开环境变量。真实 sink 发出 binary CloudEvents，更新事件使用 image.updated。依据 [Zot 2.1.23 官方文档](https://zotregistry.dev/v2.1.23/articles/events/)。
- 两图保留于 `apps/web/public/guides/`，同时有 `.drawio` 和 `.svg`。本机 drawio wrapper 目标缺失，沿技能的 diagrams.net 浏览器回退渲染并检查；图注明确为配置示意图，未冒充产品截图。配置正文提供图中信息的文字说明。

## 公开镜像、构建与安全审查

匿名读取公开 Registry 的最新结果为 Basic challenge，没有 Bearer realm/service/scope；tag 列表与已知固定 manifest 均未证实可匿名读取，不能据此断言标签不存在。见 `public-sync.jsonl`。本任务没有 push、发布、生产部署或真实云数据写入。

常规 Sync Docker 构建曾因上游模块下载 `unexpected EOF` 失败，失败日志保留。实际候选用本机已验证缓存交叉编译，构建信息为 Go 1.27.4；采用相同 scratch、UID/GID 65532、CA、只读根文件系统和受限 Compose 形态。生成用的 `Dockerfile.local`、构建信息、镜像标签与 inspect 均保留，不能把该本地构建结果视为远端 CI 通过。

安全审查入口是 `evidence/candidate-20261210-resume/security-review.diff`，完整源码变更为同目录 `full-source.diff`。需重点复核 SFTP 原始文件/旧对象发布、同名及链接边界、已知 Shell 配置写入、HTTP 省略路由、密钥互异和 API 客户端权限。独立安全审查由协调者安排，本 Worker 没有代替独立审查给出放行结论。

Modern Web Guidance：采用 accessibility 的 “Validate Sequential Navigations using keyboards alone” 要求，对代码区做实际键盘验证；没有给原生按钮或链接添加重复的 Enter/Space 处理，保留已有焦点、语义与实时提示。

## 复现与回退

```sh
cd /Users/macadmin/orca/workspaces/xfer/xfer-install-copy-fix
git show 6b588b8c3045e4c53acdfe6132df29d7ead6ec2c --stat
make installer-check
python3 apps/web/scripts/test-path-http.py http://127.0.0.1:4174
REGISTRY_SYNC_EVIDENCE_DIR="$PWD/dist/recheck-sync" python3 apps/sync/tests/e2e/minimal.py
python3 apps/web/scripts/test-locales.py 7701d729-fb35-41ee-bc38-d1d75c380cf2
```

以上验证均限本地。回退预览可恢复保留的旧预览备份；CLI 可通过现有安装器显式选择仍保留的旧固定包。不要为回退删除 Relay objects、Sync 队列卷或用户配置。已保留固定版本的包不应重新打包覆盖；若运行代码变化，创建新候选版本并重新校验。`/tmp` 的预览和下载缓存不保证重启后保留，项目内 `dist/releases/` 仍保存制品。
