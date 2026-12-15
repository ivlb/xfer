# 部署入口

当前使用 [公开部署指南](public-deployment.md) 与 `../deploy/` 中的脱敏 Compose/config 示例。源仓的私有地址、主机配置、旧发布记录及 CI 发布编排未迁入；所有端点和秘密必须在部署环境注入。

本地候选镜像从 `apps/sync` 上下文构建，在根目录运行 `make sync-image`。默认使用 scratch、UID 65532、只读根文件系统和隔离持久卷；与现有 Zot 共用 bind 目录时 `compose.zot.yaml` 显式使用 root 与 DAC_OVERRIDE，需按实际部署的目录权限审查。不得让两个实例共用活动 SQLite 数据目录。

迁移验收运行 `XFER_SYNC_TEST_IMAGE=xfer-sync:1.3.2 make sync-test-container sync-test-notification`。测试只创建本地隔离资源与随机 loopback 端口，退出时清理自己的容器和卷；证据保存到本地 `apps/sync/artifacts/`。真实云 Registry、生产资源与群通知需要单独授权及验收。

## 统一命名候选的升级

当前源码将 Go 模块、命令和容器入口统一为 `xfer-sync`。更名候选使用 `XFER_SYNC_CONFIG`、`XFER_SYNC_HEALTH_URL`、`XFER_SYNC_IMAGE`，指标前缀为 `xfer_sync_`，容器路径为 `/etc/xfer-sync` 与 `/var/lib/xfer-sync`。旧版配置请从对应 Git revision 获取。

升级先停止旧服务并备份一致性数据库。Compose 项目名改为 `xfer-sync` 后，默认命名卷也会变更；必须显式复用原有 queue 卷，或把一致性备份恢复到新卷，确认 `STORAGE.PATH` 指向原数据库。不要直接以新项目名启动后把空队列当作完成迁移。可在覆盖文件中指定现有卷：

```yaml
volumes:
  queue:
    external: true
    name: YOUR_EXISTING_QUEUE_VOLUME
```

在现有 `.env` 中同步更换应用配置、健康检查和镜像变量名称，在监控中更新 `xfer_sync_` 指标前缀。数据目录的磁盘锁保留旧文件名，以使新旧二进制仍争用同一互斥锁；不要删除锁文件或并行运行两个实例。已有 SQLite 迁移脚本与 checksum 保留原字节，命名变更不转移 owner、intent 或队列内容。

本轮候选尚未发布，当前配置需搭配本轮二进制或从当前源码构建的镜像：

```sh
# 在当前候选源码根目录运行
make sync-image LOCAL_IMAGE=xfer-sync:1.3.2-rename-candidate
# 将 .env 中 XFER_SYNC_IMAGE 设置为 xfer-sync:1.3.2-rename-candidate
```

旧固定版本归档的容器入口与本分支不同，请搭配历史版本指南使用。回滚需先停服并使用相应版本的配置和升级前一致性备份。
