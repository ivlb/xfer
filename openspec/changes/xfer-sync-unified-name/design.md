# 更名边界

新模块为 xfer-sync，入口为 cmd/xfer-sync，镜像与二进制统一 xfer-sync。环境变量使用 XFER_SYNC_，指标使用 xfer_sync_，容器目录采用 /etc/xfer-sync 和 /var/lib/xfer-sync。同步修改测试源码与固定通知样本的引用，但不运行测试。

升级需先停旧进程并保留一致性数据库备份，将原持久卷显式复用给新 Compose。Compose 项目名变更会改变默认卷名，不能让新实例误用空卷。历史二进制和镜像使用 Git 中的旧版指南，当前指南不伪造旧镜像的入口或标签。旧实例的数据目录锁保留原磁盘文件名作为兼容标识，避免更名后的程序绕过已有进程锁。已有数据库 SQL、checksum、owner、intent 和 policy revision 不因服务命名变更修改。

构建 Go 二进制及前端静态包，本地交付。回退采用升级前镜像与配置和一致性快照，勿把更名误作 schema 回滚。
