# CLI 契约

- `xfer upload <文件|目录|HTTP(S) URL|镜像>` MUST 识别来源并上传 Kodo。URL MUST 以路径最后一段命名，拒绝无文件名、非法路径和非 HTTP(S) 来源。普通不存在的文件路径 MUST 明确报错。
- `xfer download <文件名|镜像>` MUST 优先精确普通文件，文件默认写当前目录。镜像 MUST 在完整验证后 docker load。中转缺失 MUST 返回 NOT_FOUND。
- `xfer hub <镜像>` MUST 先查询中转。命中 MUST 校验下载并导入后推送。完整缺失 MUST 回源 Registry 并推送。部分存在、认证、网络和校验失败 MUST 保留现状并报错。
- 三个命令 MUST 支持 `@<镜像列表文件>`，先验证全列表再按顺序执行，项目成功或失败 MUST 显示对应引用。空列表 MUST 拒绝。
- `download prefix` MUST 保留显式对象范围和归档落地语义，不自动导入。`hub -p/--project` 和现有配置 MUST 保持兼容。
