# Xfer 开发与发布

Relay 位于 `apps/relay`，使用根 Go module；Sync 位于 `apps/sync`，保留独立 Go module、VERSION 与 CHANGELOG；官网位于 `apps/web`。Relay 正式版本由根 VERSION 记录，四个平台共用同一源码 revision。

```sh
make check build
make sync-setup sync-check sync-test-race sync-build
npm --prefix apps/web ci --ignore-scripts
make web-build
make sync-image LOCAL_IMAGE=xfer-sync:3.0.0
XFER_SYNC_TEST_IMAGE=xfer-sync:3.0.0 make sync-test-container sync-test-notification
```

根 `make check` 包含格式、Shell 语法、Go vet、Relay 测试与隔离安装生命周期，不包含 Sync，也不证明真实云端连通。Sync 容器回归仅创建并清理自己的隔离容器、网络和卷；它验证本地 Registry 同步与 HTTPS 通知捕获，不发送真实群消息。

## 正式制品

从干净且已提交的 revision 打包，不覆盖已发布固定版本。Relay 版本由 VERSION 设置，归档内 `release.json` 与二进制 `version --json` 记录完整 commit、version、buildTime、OS 与架构。

```sh
PLATFORMS="darwin/amd64 darwin/arm64 linux/amd64 linux/arm64" make web-release
python3 .github/scripts/verify-relay.py "dist/releases/$(cat VERSION)" "$(cat VERSION)" "$(git rev-parse HEAD)"
XFER_RELEASE_BASE_URL=https://xfer.vlb.cn/releases XFER_VERSION="$(cat VERSION)" make web-build
```

固定归档与同名 SHA256 位于 `dist/releases/<version>/`；`latest/` 为安装兼容别名。安装脚本固定正式版本，单行入口是 `curl -fsSL https://xfer.vlb.cn/install.sh | sh`。安装失败保留原程序；缺 PATH 时只处理默认 Bash/Zsh 的普通启动文件，当前终端使用安装器打印的完整路径。未知 Shell、ZDOTDIR、自定义安装目录与符号链接配置由用户配置。

Sync 使用 Docker build context `apps/sync`。镜像 OCI labels 的 version 来自 `apps/sync/VERSION`，revision 来自当前完整 Git SHA。从该镜像执行 `docker save | gzip` 生成固定版本归档及 SHA256，官网提供可校验、可隔离运行的下载。Registry 发布是独立步骤：须先核对目标命名空间权限及标签不存在，发布后独立读取 digest，并检查匿名读取；不得为了发布改变访问策略。`make sync-release-image` 的人工发布目标统一为 `public/xfer-sync`，保留固定标签和 alias 规则。CI 不执行发布；发布前须核对目标和权限，避免覆盖已有固定标签。

## 官网部署与回滚

官网使用既有 Cloudflare Workers Static Assets，配置为 `apps/web/wrangler.jsonc`，目标 Worker 为 `xfer-web`，自定义域名为 `xfer.vlb.cn`。`make web-deploy` 使用已有授权账户的 Wrangler OAuth 执行构建与部署。部署前须保存活动 deployment ID、version ID，以及官网旧安装器和全部可下载旧固定版本的字节与 SHA256。

Workers 静态部署只服务本次目录中的文件。每次从空构建目录开始，恢复已发布的旧固定版本归档，再加入当前正式版本、四平台包及校验、Sync 归档；不要部署测试日志、截图、配置或源码。先 dry-run，再部署并从公网复核中英文、桌面/390px、复制、HTTPS 安装、版本与 SHA256。失败时用已记录旧 version ID 执行 `wrangler rollback <version-id> --name xfer-web --yes`，确认旧入口恢复后继续修复。

## 本地开发与功能边界

`make web-dev` 或 `make web-preview` 提供本地页面；需要本地安装器时显式设置 `XFER_RELEASE_BASE_URL=http://127.0.0.1:<port>/releases`。正式文档与安装器使用 HTTPS 公网地址。

SSH 使用密钥或已有 agent、已验证 known_hosts 和专用远端目录，不执行远端 Shell。上传文件以 SFTP hardlink 原子发布；服务器不支持扩展时保留对象并返回失败。恢复 `put --key` 在发布前重新核对路径、普通文件类型、大小与 SHA256，不自动删除或回退服务器数据。

`xfer test` 为 15 秒只读探测：配置错误退出 2，网络、权限或超时退出 1，SIGINT 退出 130；JSON schemaVersion 1 保持不变。七牛限量列表不等于传输读写权限，SSH 目录检查不等于文件传输成功。Kodo 文件接收写入本地目录并拒绝覆盖，旧镜像/对象格式仍兼容。

发布验收应区分交叉编译、原生执行、仿真、隔离 Registry 与真实 Provider；Go 测试和本地 Compose 成功不能替代真实云验收。

## 双平台镜像流水线

Sync 当前版本为 `3.0.0`。两个平台都构建 `linux/amd64`，源码与版本 OCI labels 随镜像记录。GitHub 仓库身份为 `ivlb/xfer`，Gitea 仓库身份为 `hlb/qiniu-kit`；这是当前 Git remotes 指向的真实路径，迁移仓库时需同步工作流和脚本中的身份校验。

| 入口 | 镜像目标 | 凭据 |
| --- | --- | --- |
| `.github/workflows/build.yml` | `ghcr.io/ivlb/xfer-sync` | 自动 `GITHUB_TOKEN`，发布 job 使用 `packages: write` |
| `.gitea/workflows/build.yml` | `<HUB_HOST>/public/xfer-sync` | Variables `HUB_HOST`、`HUB_USER`，Secret `HUB_PASSWD`；取源码使用只读 Secret `GITEA_TOKEN` |

Gitea Actions runner 需提供 Bash、Git、Python 3、jq、Docker CLI、Buildx 和可用 Docker daemon，以及构建依赖网络。GitHub 使用 `ubuntu-24.04` runner。主分支、版本标签和手动运行规则如下。

- PR 及非发布分支的手动运行只构建本地候选，不传入镜像发布凭据。
- main push 或 main 手动运行发布 `dev-<7位SHA>`，OCI version 为 `3.0.0-dev.<7位SHA>`。
- `v3.0.0` 或 `sync-v3.0.0` 标签发布 `3.0.0` 与 `latest`。标签版本必须等于 `apps/sync/VERSION`，不匹配会在登录和发布前失败。
- 已有 tag 仅在完整 SHA、版本和平台等身份匹配时复用。只有确认 manifest 缺失才构建，认证、网络和未知错误直接失败。发布后按 digest 读取配置再次核对，日志摘要输出完整 revision 与 digest。

原 `.github/workflows/check.yml` 的验证工作流独立保留。镜像工作流负责构建和身份检查，功能测试由使用者验收。工作流通过 concurrency 声明各自发布 job 的排队约束；GitHub 支持该机制，Gitea 的实际支持以部署实例为准。它们没有部署、机器登录或通知步骤。

两个平台是独立构建，OCI source label 分别指向对应 Git 服务，记录各自的 digest。跨工作流或外部写入者仍可能与 Registry tag 写竞争，正式固定标签建议启用 Registry 端不可变保护，不能把 CI 排队当作通用远端 CAS。

本地源码的 3.0.0 尚未代表 GHCR 或 Hub 已有该标签。工作流实际成功后再使用固定镜像，例如：

```sh
docker pull ghcr.io/ivlb/xfer-sync:3.0.0
```

首次创建 GHCR 包后的可见性与权限由 GitHub Packages 设置决定。私有包由部署端使用具有包读取权限的身份登录；流水线不自动改变包可见性。GitHub 与 Gitea 的 Actions 页面均可手动选择 main 构建；本文不执行源码推送、标签推送或远端运行。
