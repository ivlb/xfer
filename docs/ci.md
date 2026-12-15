# 项目流水线

GitHub 和 Gitea 分别以 `.github/workflows/build.yml`、`.gitea/workflows/build.yml` 为入口，共用 `scripts/ci-build.sh` 和 `scripts/ci-image.sh`。GitHub 使用三个构建 job。Gitea 的 `package` job 检出一次源码，在同一个 Runner 执行槽中同时启动三路打包，日志按 `[relay]`、`[sync]`、`[web]` 标识。每路独立收集退出状态，成功制品分别保存 7 天。三路打包及制品上传全部成功后才允许发布镜像。

| 模块 | 构建内容 | Artifact 名称 | 内容 |
| --- | --- | --- | --- |
| Relay | Darwin/Linux，amd64/arm64 | `relay-<完整SHA>` | 四个 tar.gz、同名 SHA256、release.json 位于每个归档内 |
| Sync | linux/amd64 OCI 镜像 | `sync-<完整SHA>` | `xfer-sync-linux-amd64.tar.gz`，可用 docker load 导入 |
| Web | Vite 与固定版本安装器 | `web-<完整SHA>` | `xfer-web.tar.gz` 静态包，Gitea 另含 `xfer-web-linux-amd64.tar.gz` 镜像 |

每个 artifact 还含 `source.json` 与 `SHA256SUMS`。源码 SHA 必须与 checkout 一致。Sync 和 Web 发布任务分别下载同次运行的制品，校验 checksum 后导入、发布并按 digest 读回镜像 source、revision、version、平台、非 root 用户与入口。若一个发布任务失败，另一个已发布的镜像保留，重跑时复核标签身份。

## 触发与版本

| 事件 | 三模块构建 | 镜像发布 |
| --- | --- | --- |
| Gitea 目标为 `dev` 的 PR，GitHub 目标为 `main` 或 `dev` 的 PR | 是，不提供发布凭据 | 无 |
| Gitea `dev` 推送或手动运行 | 是 | Hub 的 Sync 和 Web，均为 `dev-<7位SHA>` |
| Gitea `main` 推送 | 否 | 无 |
| GitHub `dev` 推送或手动运行 | 是 | 无 |
| GitHub `main` 推送或手动运行 | 是 | GHCR 的 Sync `dev-<7位SHA>` |
| `v0.3.0` 或 `relay-v0.3.0` | 是，版本必须匹配根 VERSION | 无 |
| `sync-v3.0.0` | 是，版本必须匹配 apps/sync/VERSION | 仅 Sync `3.0.0`，成功后更新 latest |
| 其他分支手动运行 | 是 | 无 |

分支构建的 Relay 和 Sync 版本形如 `<模块版本>-dev.<7位SHA>`。Sync 发布标签必须有 `sync-` 前缀，避免混淆根目录 Relay 版本。Web 包版本来自 package.json，Gitea 增加相同的开发版本后缀。网页与安装器的 Relay 固定版本来自根 VERSION，Gitea Web 包和镜像的下载链接指向 `https://xfer.vlb.cn/releases`。构建 Web 不复制历史 dist 和本地 releases/latest，候选 Relay 包不会变成网站的正式下载。

push 和 PR 只在产品、构建入口或构建文档变化时运行。版本标签独立触发，无须修改文件。源码版本标签与 VERSION 不一致会在构建中失败，不能登录 Registry。功能测试由用户执行，统一工作流只构建与核对制品身份。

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

Web 静态包可在独立目录解压，用于已授权的人工发布。正式网站的 releases 目录、旧固定安装包和 Sync 下载资源须由部署者完整保留，不能将该静态包直接覆盖后删除历史资源。流水线不修改 Cloudflare、生产服务或 Registry 可见性，不上传 Relay 正式 release 或推送新的 Git 标签。

故障定位时保留失败 SHA、job、具体 step 和脱敏原始日志。更新工作流后请在新提交上运行，旧任务重跑仍使用旧版工作流。回滚工作流采用正常 revert 提交，保留已发布镜像和历史制品。
