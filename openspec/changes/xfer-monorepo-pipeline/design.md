# 设计

GitHub 使用三个独立构建 job。Gitea 在同一 job 内并行启动三个 scripts/ci-build.sh 进程，单个 Runner 执行槽也能同时打包。分别等待退出状态并上传成功模块，任一失败都阻止 Sync 发布。Gitea checkout 使用自动 job token，可通过既有 GITEA_TOKEN 覆盖。GitHub 和 Gitea 分别采用兼容的 artifact Actions 版本。

Gitea 使用 Docker 默认 BuildKit 及 hub.vlb.cn 的 Go、Node 镜像。Relay 与 Web 从已核对 SHA 的 Git 归档构建，通过本地导出器取回制品，避免依赖 Docker 宿主机挂载 Runner 工作目录。Go 模块使用可配置的国内代理，Web 使用锁文件中的腾讯镜像源。

Gitea 以 dev 为分支推送和 PR 目标，GitHub 使用 main 和 dev。两端均支持正式版本标签和手动运行，构建所有模块。Relay 的 v/relay-v 标签校验根 VERSION，Sync 的 sync-v 标签校验 apps/sync/VERSION。普通构建使用模块版本加完整源码身份，Web 固定安装器版本保持根 VERSION，候选包不进入网站 releases/latest。

每个模块在 dist/ci/<module> 输出归档、SHA256 与包含完整源码 SHA 的 source.json。Web 在干净目录直接运行 Vite 与安装器渲染，防止历史 dist 或候选下载目录混入。Sync 构建一次，产出 Docker save gzip，发布 job 从同次运行 artifact 加载、复核身份并发布，不重复构建。

Gitea 在 Web 打包进程复用静态归档构建 Caddy 镜像，非 root 监听 8080。dev 向 Hub 分别发布 Sync 和 Web 的 dev-SHA，两个发布 job 各自验证同次制品和远端 digest，部分成功时保留已发布标签，重跑核对身份后复用。GitHub main 向 GHCR 发布 Sync dev-SHA，sync-v 仅发布 Sync 固定版本与 latest。发布凭据只传发布步骤，认证和网络失败不当作镜像缺失。发布依赖全部构建 job，失败时仍保留其他成功模块制品。生产部署、Relay 公网固定下载、Cloudflare 和包可见性保持人工授权边界。

不依赖 Gitea 不支持的 concurrency 字段。使用唯一 revision 标签减少并发冲突，固定 release 标签须配合 Registry 不可变保护。重跑可以复用身份匹配的远端镜像，不能宣称具有跨客户端 CAS。

回滚通过正常提交恢复工作流，不更改迁移或用户数据。旧流水线失败截图缺具体 step 日志，本次不宣称确认其根因。
