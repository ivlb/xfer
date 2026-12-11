# Xfer CI 构建交付与本地验收

日期：2026-12-11，工作区 `/Users/macadmin/orca/workspaces/xfer/xfer-install-copy-fix`。
开始时分支 `fix/xfer-first-use-zh`，HEAD `22928011e1218a59acb5fc9aecec8d2db768c11f`，与指定的已验收提交一致。
本次只修改 `.github` 和本报告证据目录；应用源码、Make、发布脚本、指南及固定预览包均未修改。
产物内记录的源码提交为上述 HEAD；CI 定义与两个校验脚本按本次提交内容在工作区验收，不能把本地产物的 revision 当成本次 CI 提交的 SHA。

## 依据与范围

- 工作区无根级/父级文件系统 `AGENTS.md`；遵守任务提供的 AGENTS 指令，并读取 ponytail、Orca orchestration 指南。
- 工程依据为 `.aistd/standards/engineering/v1.0/docs/ci-cd.md`：CI 作为 Make/脚本的薄适配层，PR 不接触发布凭据，构建与发布分离。
- 实际读取原 `.github/workflows/check.yml`、根/两个应用 Makefile、Relay 打包脚本、Sync Dockerfile/check/release-image 脚本和 README 中的正式约定。
- 原 CI 对所有分支上命中路径的 push/PR 运行验证；保留这一约定，路径覆盖扩展为 `.github/**`，使校验脚本改动也触发 CI。
- Relay 仍只支持 darwin/amd64、darwin/arm64、linux/amd64、linux/arm64 的 tar.gz，版本仍由现有 `VERSION` 参数传入。
- Sync 保留模块/二进制名 `registry-sync`、VERSION `1.3.1`、人工 `make sync-release-image` 稳定版/`dev-<sha7>`/latest 语义；工作流不调用发布入口。

## LumiMax 实际基线及适用性

只读对照 `/Users/macadmin/orca/workspaces/lumimax/dev-image-reuse-deploy`，实际 HEAD 为 `4a16a3d763d271b68e81e031cef7ae18f7e097f1`。
已读取隐藏目录 `.github/workflows/build.yml`、共享 `scripts/ci-image.sh`、`scripts/ci-pnpm.sh` 和 `docker/Dockerfile`/`docker/README.md`；这些读取文件无本地修改。
已确认还存在 `.gitea/workflows/build.yml`，本任务目标仍是 Xfer 已有的 GitHub Actions 适配器。

| 可复用点 | Xfer 中的处理 |
| --- | --- |
| 分开验证、构建和发布阶段 | 四个 job：原 Go verify、web-build、relay-package、依赖 verify 的 sync-image |
| 并发分组及明确超时 | 按 workflow/ref 分组，只取消旧 PR；每个 job 10–30 分钟超时 |
| 锁文件安装和依赖缓存 | 保留已有 Go 缓存与 Node 22/npm cache，执行 `npm ci --ignore-scripts` |
| 检查实际镜像平台与完整 OCI revision | 新校验脚本检查 linux/amd64、uid、完整 revision、正式 VERSION label |
| 构建错误必须停止 | Make/脚本非零直接失败；没有 `continue-on-error`，并执行负向回归 |
| 共享构建入口 | 使用 Xfer 现有 Make 目标；没有复制另一套 build 或镜像构建器 |

LumiMax 的 dev 分支限定、GHCR/Hub 推送与复用策略、GitHub sha7/Gitea sha6 标签、SSH 部署、飞书通知密钥、Nest/pnpm/Turbo、多进程单镜像与数据库启动逻辑不适用于本任务，因此没有移植。
Xfer 是独立 Go 模块、静态官网与 scratch Sync 镜像，普通 CI 无需镜像仓库登录、发布密钥或仓库设置变更。

## 实现

- `.github/workflows/check.yml`：保留原有所有 Go/installer/race/container/notification 门禁；分开构建；官网和 Relay 以完整 SHA 命名上传 7 天 CI artifact，缺失产物即失败。
- 官网 job 先清理它自身的干净 runner checkout 中的历史 `apps/web/dist`，再调用 `make web-build`，避免历史预览包和旧 JS 混入 artifact；本地对等命令在临时源码副本执行。
- Relay 调用 `make web-release`，使用独立的未发布候选版本 `0.0.0-ci.<完整 SHA>`；上传版本目录，不上传 latest 别名。没有修改 tag、固定官网版本或正式发布流程。
- `.github/scripts/verify-relay.py`：核对四个平台的精确文件集合、SHA256、包内普通文件、版本/提交/平台/buildTime、Mach-O/ELF 与 Go 构建架构；执行宿主平台 `version --json` 核对实际版本。
- `.github/scripts/verify-sync.py`：核对本地镜像的 linux/amd64、`65532:65532`、完整源码 revision 和 VERSION label。
- Sync 仍调用 `make sync-image` 与原有两项隔离验收；本地使用专属 `registry-sync:ci-task-6169d0cc557f`，未覆盖原镜像标签。

## 实际验证结果

环境为 Intel macOS/Darwin x86_64，Go 通过 GOTOOLCHAIN 环境变量选择与工作流相同的 1.27.4；Node 22.22.0、npm 10.9.4、Python 3.12.8。
本地 Docker Engine 29.8.2 运行于 linux/amd64 VM，Compose 5.5.0；不是 GitHub runner。
完整命令、环境覆盖、用时及退出码见 `commands.jsonl`，输出见 `checks.log`。

| 检查 | 实际退出码与证据 |
| --- | --- |
| actionlint 1.7.7 静态校验 workflow | 0；YAML、表达式及 job/step schema 校验完成 |
| `make check build sync-setup sync-check sync-test-race sync-build` | 0；含 Relay 测试、installer 生命周期、Sync vet/test/依赖 verify 和 race |
| 临时 web 源码副本 `npm ci --ignore-scripts` / `make web-build` | 均 0；757B HTML、65,783B JS、9,956B CSS，installer 可执行 |
| 官网产物断言及临时端口 HTTP smoke | 0；HTML、installer、favicon、引用 JS/CSS 全部 HTTP 200；无历史 releases |
| `VERSION=0.0.0-ci.22928011e1218a59acb5fc9aecec8d2db768c11f PLATFORMS='darwin/amd64 darwin/arm64 linux/amd64 linux/arm64' XFER_RELEASE_DIR=/tmp/xfer-ci-task_6169d0cc557f/releases make web-release` | 0；四个平台及各自 SHA256 清单 |
| `verify-relay.py <版本目录> <版本> 22928011e1218a59acb5fc9aecec8d2db768c11f` | 0；四包格式、架构、build info、metadata、校验和；Darwin amd64 原生运行 |
| `make sync-image LOCAL_IMAGE=registry-sync:ci-task-6169d0cc557f REVISION=22928011e1218a59acb5fc9aecec8d2db768c11f` | 0；使用现有 Dockerfile 与 Go 1.27.4 toolchain，未使用替代 Dockerfile |
| `verify-sync.py <docker-inspect-json> <revision> 1.3.1` | 0；Linux amd64、非 root 用户、version/revision label 一致 |
| `REGISTRY_SYNC_TEST_IMAGE=registry-sync:ci-task-6169d0cc557f make sync-test-container` | 0；21 项 PASS，failures 为空，报告 `sync-container.json` |
| 同一镜像 `make sync-test-notification` | 0；两个本地目标 digest 一致、持久 outbox=sent、临时 HTTPS 捕获，报告 `sync-notification.json` |
| 失败传播回归 | 回归程序 0；损坏 SHA、错误 Relay commit、错误镜像架构/revision 的被测命令分别退出 1；Go 模拟失败 23 经 Make 变成 2，bash -e 停止且下一步标记未创建 |
| 原资源与预览保护 | 0；53 个 dirty/untracked 预览文件逐字节 SHA256 不变，4174 HTTP 200；原有 207 个容器、526 个卷的 ID/名称集合相同，无本次测试遗留容器或卷 |

Relay 产物架构为 Mach-O x86_64、Mach-O arm64、ELF x86-64、ELF AArch64，四包均 `CGO_ENABLED=0`。
只有 Darwin amd64 做了原生执行；另外三个是交叉编译及静态格式/架构验证，没有宣称原生运行或仿真运行通过。
SHA256 完整清单见 `relay-SHA256SUMS`，包保留于 `/tmp/xfer-ci-task_6169d0cc557f/releases/0.0.0-ci.22928011e1218a59acb5fc9aecec8d2db768c11f/`。

Sync 镜像 ID：`sha256:963a009608666f6c5c0238ad065b8d8edf3193a5890a169263326495fce12b08`。
实际执行包括只读 rootfs/uid 65532、空卷初始化、readiness、容器内 healthcheck、重启、SQLite 备份恢复、目录锁、真实本地 Zot webhook 同步、失败目标和并发重试。
Sync 在本机 Docker Linux amd64 VM 中实际执行，未做 arm64 镜像构建或架构仿真。
容器验收所用 Docker push/通知调用仅发生于随机隔离的本地 Zot/HTTPS 捕获；工作流没有镜像仓库发布动作，也没有向外部聊天发送消息。

## 未验证项与交付边界

- GitHub 托管 runner、Actions 工具链安装/缓存/并发取消和 artifact 上传未实际执行；本地命令与 actionlint 成功不能替代远端工作流运行证明。
- 本地构建命中 Docker 依赖缓存、使用本机已存在的基础镜像/Zot；GitHub 首次拉取这些公共镜像与 Go toolchain 的网络可用性仍由 runner 首跑验证。
- 未执行云镜像仓库连接、真实通知服务、公开 release、签名、部署或网站视觉回归；本次没有产品 UI 改动。
- Sync 原有可选旧镜像回滚对比未传 `REGISTRY_SYNC_ROLLBACK_IMAGE`；本次验证了同版本重启与备份恢复。
- 本机产物只用作验收，不能作为公开发布或最终 CI 提交的正式 release。临时源码、原始完整容器日志与镜像 inspect 位于 `/tmp/xfer-ci-task_6169d0cc557f`；通知原始证据在 `apps/sync/artifacts/notification-card-20261211T125750`。
- 回退此变更只需回退本次 CI/证据提交，不涉及应用或数据迁移；未更改 Docker 服务、既有容器/卷、4174 预览、发布凭据或仓库权限，未 push 代码。
