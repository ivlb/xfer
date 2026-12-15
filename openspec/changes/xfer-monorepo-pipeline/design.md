# 设计

两边单一 build.yml 编排三个独立构建 job，复用 scripts/ci-build.sh，明确准备 Go、Node、Docker Buildx 与 Python/jq。Gitea checkout 使用自动 job token，可通过既有 GITEA_TOKEN 覆盖，避免依赖人工 token 才能取本仓库。GitHub 和 Gitea 分别采用兼容的 artifact Actions 版本。

Gitea 以 dev 为分支推送和 PR 目标，GitHub 使用 main 和 dev。两端均支持正式版本标签和手动运行，构建所有模块。Relay 的 v/relay-v 标签校验根 VERSION，Sync 的 sync-v 标签校验 apps/sync/VERSION。普通构建使用模块版本加完整源码身份，Web 固定安装器版本保持根 VERSION，候选包不进入网站 releases/latest。

每个 job 在 dist/ci/<module> 输出归档、SHA256 与包含完整源码 SHA 的 source.json。Web 强制清理构建目录并直接运行 Vite 与安装器渲染，防止历史 dist 或候选下载目录混入。Sync 构建一次，产出 Docker save gzip，发布 job 从同次运行 artifact 加载、复核身份并发布，不重复构建。

Gitea dev 向 Hub 发布 Sync dev-SHA，GitHub main 向 GHCR 发布 Sync dev-SHA，sync-v 发布固定版本与 latest。发布凭据只传发布步骤，认证和网络失败不当作镜像缺失。发布依赖全部构建 job，失败时仍保留其他成功模块制品。生产部署、Relay 公网固定下载、Cloudflare 和包可见性保持人工授权边界。

不依赖 Gitea 不支持的 concurrency 字段。使用唯一 revision 标签减少并发冲突，固定 release 标签须配合 Registry 不可变保护。重跑可以复用身份匹配的远端镜像，不能宣称具有跨客户端 CAS。

回滚通过正常提交恢复工作流，不更改迁移或用户数据。旧流水线失败截图缺具体 step 日志，本次不宣称确认其根因。
