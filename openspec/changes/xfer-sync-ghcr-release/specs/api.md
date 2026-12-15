# Actions 镜像契约

- apps/sync/VERSION MUST 为 3.0.0，当前 Docker/Compose 和开发示例 MUST 匹配该版本。历史版本记录 MUST 保留。
- GitHub MUST 发布 ghcr.io/ivlb/xfer-sync；Gitea MUST 使用显式 Hub 配置发布 public/xfer-sync。
- PR MUST 只构建，且不得接触发布凭据。版本标签 MUST 与文件版本匹配，失败必须发生在发布前。
- 已有标签 MUST 核验 linux/amd64、OCI revision 和 version。未知探测错误 MUST 阻断。
- 发布 MUST 记录并核验 sha256 digest。latest MUST 仅随正式版本更新。
- 运行凭据 MUST 只写私有临时 Docker 配置并在退出清理。流水线不得自动部署或外发通知。
