# Sync 运行契约

- 新 Go import、命令、Docker entrypoint、Compose 示例 MUST 使用 xfer-sync。
- 新环境变量 MUST 使用 XFER_SYNC_ 前缀，Prometheus 指标 MUST 使用 xfer_sync_ 前缀。应用配置和 healthcheck 使用 XFER_SYNC_CONFIG 与 XFER_SYNC_HEALTH_URL。
- 旧数据目录 MUST 继续满足目录独占。用于旧二进制互斥的磁盘锁文件 MUST 保持兼容，不能仅更换锁名绕过旧进程。
- 来源归属 MUST 保留。旧发布的准确配置 MUST 从其历史 revision 查阅，当前指南不得将新路径套入旧镜像。
- 数据迁移 SQL 和 checksum MUST 保持原值。升级 MUST 显式复用原持久数据卷并重命名运行环境及监控配置。
