# 项目流水线

GitHub 和 Gitea 分别以 `.github/workflows/build.yml`、`.gitea/workflows/build.yml` 为入口，共用 `scripts/ci-build.sh` 和 `scripts/ci-image.sh`。GitHub 使用三个构建 job。Gitea 的 `package` job 检出一次源码，在同一个 Runner 执行槽中同时启动三路打包，日志按 `[relay]`、`[sync]`、`[web]` 标识。每路独立收集退出状态，成功制品分别保存 7 天。三路打包及制品上传全部成功后才允许发布镜像。

| 模块 | 构建内容 | Artifact 名称 | 内容 |
| --- | --- | --- | --- |
| Relay | Darwin/Linux，amd64/arm64 | `relay-<完整SHA>` | 四个 tar.gz、同名 SHA256、release.json 位于每个归档内 |
| Sync | linux/amd64 OCI 镜像 | `sync-<完整SHA>` | `xfer-sync-linux-amd64.tar.gz`，可用 docker load 导入 |
| Web | Vite 与固定版本安装器 | `web-<完整SHA>` | `xfer-web.tar.gz` 静态包，Gitea 另含 `xfer-web-linux-amd64.tar.gz` 镜像 |

每个 artifact 还含 `source.json` 与 `SHA256SUMS`。源码 SHA 必须与 checkout 一致。Sync 和 Web 发布任务分别下载同次运行的制品，校验 checksum 后导入、发布并按 digest 读回镜像 source、revision、version、平台、非 root 用户与入口。若一个发布任务失败，另一个已发布的镜像保留，重跑时复核标签身份。

## 触发与版本

| 事件 | 三模块构建 | 发布目标 |
| --- | --- | --- |
| 两端目标为 `main` 或 `dev` 的 PR | 是，不提供发布凭据 | 无 |
| Gitea `dev` 推送或手动运行 | 是 | Hub 的 Sync 和 Web，均为 `dev-<7位SHA>` |
| Gitea `main` 推送或手动运行 | 是 | Hub Web `main-<7位SHA>`，验证后更新 `latest`，不重启容器 |
| GitHub `dev` 推送或手动运行 | 是 | 无 |
| GitHub `main` 推送或手动运行 | 是 | GHCR Sync `dev-<7位SHA>`，独立部署公网 Workers |
| `relay-v0.3.0` 或历史 `v0.3.0` | 匹配根 VERSION | 各自的 Relay Release，新站默认使用 `relay-v` |
| `sync-v3.0.0` | 匹配 apps/sync/VERSION | Sync `3.0.0` 和 `latest`，发布成功再创建离线包 Release |
| `web-v0.1.0` | 匹配 apps/web/package.json | 双端 Web Release；国内额外发布 Web `0.1.0` 镜像，不移动 `latest` |
| 其他分支手动运行 | 是 | 无 |

模块标签由维护者推送到各自仓库。两侧均从同次工作流读取相应制品，核对版本、提交、SHA256 和 Relay 包内元数据，创建草稿、上传附件，再公开并匿名读回。分支候选不作为正式下载。GitHub 使用发布 job 的 `contents: write`；Gitea 需要仅能写入目标仓库 Release 的 Secret `XFER_RELEASE_TOKEN`，与只读 checkout 凭据分离。两个仓库的正式附件均须允许目标用户匿名读取。限制正式标签和 main 的写权限；Gitea 应串行执行正式发布以防旧任务倒推 latest。

push 和 PR 按工作流 paths 过滤，标签独立触发。版本不符时构建失败。发生部分失败时，只重跑失败的发布 job，保留同次构建制品；重建会改变时间戳和 SHA256。已有附件校验冲突时停止，不删除历史版本。若平台不提供按标签查询草稿，须先人工核对残留草稿和附件再续传。已发布镜像不会因另一项目失败而自动删除。

## Runner 与凭据

GitHub 使用 ubuntu-24.04，自动准备 Go 1.27.4 与 Node 22。Gitea 使用现有 ubuntu-latest Runner 标签，需要支持 JavaScript Actions、Bash、Git、Python 3、GNU sed、gzip、sha256sum、jq、Docker CLI、Buildx 和 Docker daemon。默认构建器需要支持 linux/amd64 和本地文件导出。三路打包共享该构建器的 CPU、内存和磁盘，实际并发度受其资源限制。

Gitea checkout 默认使用自动 job token，可用既有只读 Secret `GITEA_TOKEN` 覆盖。凭据交由 checkout action 处理，关闭持久化。Gitea 从 `gitea.com/actions` 获取所有工作流 Action，包括 v3 Node 20 版制品上传与下载。GitHub 制品使用 v4。两端均固定完整 commit。

### Gitea 构建镜像准备

三路均使用 Docker 默认构建器内置的 BuildKit。Relay 和 Web 通过 `git archive` 传入当前提交的构建文件，直接导出安装包和静态包。Sync 最终镜像基于 `scratch`。Runner 需要能匿名拉取以下 linux/amd64 基础镜像，完整引用可用 Gitea Actions Variables 覆盖，也可固定到 digest。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `SYNC_BUILD_IMAGE` | `hub.vlb.cn/public/docker/golang:1.27.4` | Relay、Sync 共用 Go 1.27.4 和 CA 证书 |
| `WEB_BUILD_IMAGE` | `hub.vlb.cn/public/node:22-alpine` | Web 使用 Node 22 和 npm |
| `WEB_RUNTIME_IMAGE` | `hub.vlb.cn/public/caddy:2.11.1-dns-l4` | Web 使用 Caddy 2 的 file-server，监听 HTTP 8080 |
| `GOPROXY` | `https://goproxy.cn` | Relay、Sync 的 Go 模块代理 |

Web 通过 `npm ci --ignore-scripts` 按 `package-lock.json` 从 `https://mirrors.tencent.com/npm/` 获取锁定依赖。Go 模块保留 `go.sum` 和 `go mod verify` 校验。Runner 还需访问 Gitea 和 `gitea.com/actions`。

需要补充工具链镜像时，在可访问 Docker Hub 的机器上将 Xfer 的 Hub 地址配置为 `hub.vlb.cn`，按需执行以下命令。

```sh
DOCKER_DEFAULT_PLATFORM=linux/amd64 xfer hub -p public golang:1.27.4
DOCKER_DEFAULT_PLATFORM=linux/amd64 xfer hub -p public node:22-alpine
```

第二条命令写入 `hub.vlb.cn/public/docker/node:22-alpine`。采用此路径时将 `WEB_BUILD_IMAGE` 设为该完整引用。工作流默认读取现有的 `public/node:22-alpine` 路径。

| 平台 | 镜像目标 | 发布身份 |
| --- | --- | --- |
| GitHub `ivlb/xfer` | `ghcr.io/ivlb/xfer-sync` | 自动 GITHUB_TOKEN，仅发布 job 有 packages write |
| Gitea `hlb/xfer` | `<HUB_HOST>/public/vlb/xfer-sync` 和 `<HUB_HOST>/public/vlb/xfer-web` | Variables HUB_HOST、HUB_USER，Secret HUB_PASSWD |

HUB_HOST 默认 `hub.vlb.cn`，可填 Registry hostname 和可选端口，不含 scheme 或项目路径。所有发布凭据仅传发布步骤，Docker 使用私有临时认证目录并在退出时清理。缺凭据会使发布 job 明确失败，已成功构建的三个模块 artifact 仍可取用。平台仓库迁移时须同步工作流与脚本的身份校验。

只有明确的 manifest 缺失才允许创建镜像。已有标签仅在 source、完整 revision、版本与平台都匹配时复用，认证、网络或未知失败均中止。GitHub 使用发布 job 排队，Gitea 不依赖 concurrency 支持。两个平台独立 Registry 和 source label，固定版本需配合 Registry 标签不可变保护，流水线没有跨客户端 CAS 能力。

## 取用与部署

在相应 Actions 运行页下载模块 artifact 并解包，先运行 `sha256sum --check SHA256SUMS`。Relay 包沿用现有安装协议。Sync 镜像归档可在目标机器执行 `gzip -dc xfer-sync-linux-amd64.tar.gz | docker load`，再按 source.json 中的 revision 对应 `xfer-sync:ci-<7位SHA>` 配置镜像。正式 Registry 镜像需等对应 publish job 成功并核对 digest。

Gitea Web 镜像由 `apps/web/Dockerfile` 直接解包同次 `xfer-web.tar.gz`，以 `65532:65532` 运行。将下方的 `SHA7` 替换为已发布的七位提交号，即可在 `http://127.0.0.1:8080` 预览。

```sh
docker run --rm -p 127.0.0.1:8080:8080 hub.vlb.cn/public/vlb/xfer-web:dev-SHA7
```

### 国内自建站

先在 `git.vlb.cn/hlb/xfer` 发布 `relay-v<版本>` 和 `sync-v<版本>`，验证 `/releases/download/<标签>/<文件>` 匿名下载、SHA256 及 `hub.vlb.cn/public/vlb/xfer-sync:<版本>` 拉取。再选择 `main-<SHA7>` 或固定版本 Web 镜像，以通过回读的 digest 部署。下面命令需在仓库根目录、已授权的部署主机执行：

```sh
export XFER_WEB_IMAGE="hub.vlb.cn/public/vlb/xfer-web@sha256:${VERIFIED_SHA256:?请设置已核对的64位摘要}"
docker compose -f deploy/web.compose.yml up -d
curl -fsS http://127.0.0.1:8080/site-config.json
```

将 `xfer.helibin.com` 解析至自建网关，配置 TLS 并反代到同机 `127.0.0.1:8080`。使用前核对公网 HTTPS、安装命令、四平台归档和 Sync 下载。回滚时用上一版 digest 和配置重新运行 Compose。不要把站点域名指向 Cloudflare Worker。镜像需要 `/bin/sh`、常用 POSIX 工具和 Caddy，运行用户 `65532:65532`，仅 `/tmp` 需要可写。

同一镜像可覆盖 `XFER_SITE_URL`、`XFER_REPOSITORY_URL`、`XFER_RELEASE_BASE_URL`（截止 `/releases/download`）、`XFER_VERSION`、`XFER_RELAY_TAG`、`XFER_SYNC_VERSION` 和 `XFER_SYNC_IMAGE`（含标签或 digest）。默认使用镜像内版本。所有参数会公开，不能含凭据。`XFER_VERSION=0.3.0` 对应 `relay-v0.3.0`，仅在旧标签确实存在时设置 `XFER_RELAY_TAG=v0.3.0`。安装客户端显式覆盖 `XFER_RELEASE_BASE_URL` 时仍走旧式 `<base>/<版本>/`。国内运行不依赖公网官网，完全离线构建还需自行镜像 Actions、Go、npm 和基础镜像依赖。

### 公网 Workers

1. 在 `github.com/ivlb/xfer` 先发布两个模块的正式 Release，验证 GHCR 正式镜像可拉取。沿用 `xfer.vlb.cn` 对应的 `xfer-web`，不创建 R2。GitHub `production` 环境限制为 `main`，设置 `CLOUDFLARE_ACCOUNT_ID` 变量及最小权限 `CLOUDFLARE_API_TOKEN` Secret。
2. 用历史可信清单确认所有旧下载，在 `XFER_LEGACY_SHA256SUMS` 多行变量中按 `SHA256  相对路径` 填入现网 `install.sh`、`releases/latest/...`、固定版本、旧 Sync 及其校验文件。不能靠猜测目录生成清单。切换安装器前审阅同次静态包的 `install.sh`，将其新 SHA256 设为 `XFER_INSTALLER_SHA256`。上线后更新清单中的安装器散列并清空临时批准值。
3. `main` 发布核对正式下载、旧文件和同次静态包，备份旧文件为 `previous-web-*`，再 dry-run、记录活动版本并部署。缺失、冲突或未经批准的安装器变化会阻止切换。禁止直接上传裸 Web 包覆盖历史目录。
4. 公网逐文件校验持续失败时，若活动版本仍属于本次发布，脚本回滚并复核旧清单。遇到并发变更、无法确认版本或发布命令中断时，检查 Actions 摘要和 Workers 历史，在 `apps/web` 用 `pnpx wrangler@4.165.0 rollback <旧版本ID> --name xfer-web --yes` 人工恢复。另行核对中英文、桌面和 390px 复制、HTTPS 安装与版本。

故障定位时保留失败 SHA、job、具体 step 和脱敏原始日志。更新工作流后请在新提交上运行，旧任务重跑仍使用旧版工作流。回滚工作流采用正常 revert 提交，保留已发布镜像和历史制品。
