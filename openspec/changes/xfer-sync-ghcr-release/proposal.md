# Xfer Sync 3.0 GitHub 与 Gitea 镜像构建

参考 Lumimax 的双平台 Actions 入口，为 Xfer Sync 增加 GitHub GHCR 和 Gitea Hub 镜像构建与发布。Sync 版本升为 3.0.0，Relay 继续独立版本。用户负责功能测试，本轮进行源码及构建交付。

GitHub 镜像目标为 ghcr.io/ivlb/xfer-sync，Gitea 读取 HUB_HOST、HUB_USER、HUB_PASSWD 并推送到 public/xfer-sync。流水线不包含部署或群通知。
