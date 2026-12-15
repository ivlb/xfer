# Xfer 全模块流水线

GitHub 与 Gitea 使用同一套构建入口，分别生成 Relay 四平台安装包、Sync linux/amd64 镜像归档和 Web 静态部署包。现有 Gitea 只有 Sync，GitHub 存在重复构建和版本标签歧义。

保留既有模块版本与部署目标，统一源码身份和制品校验，三项构建成功后才允许 Sync 发布。功能测试由用户执行，本轮不运行测试或生产部署。
