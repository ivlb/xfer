# `xfer download` · Kodo

- 精确普通文件 MUST 优先。镜像列表的每项 MUST 按镜像处理并在失败时标识项目。显式 `prefix`、`object`、`objects` 和目的目录形式 MUST 继续按原范围列举。
- 自动获取 MUST 只接受语法明确的 Docker 镜像引用。镜像带 tag、SHA256 digest 或明确 Registry 时具备自动回源来源。无明确来源的缺失输入 MUST 返回 `NOT_FOUND`。
- 回源 MUST 以 archive、`.ref`、`.sha256` 全部明确缺失为条件。权限、网络、超时和元数据异常 MUST 作为查询失败处理。部分对象存在 MUST 报不完整并保留已有对象。
- 各对象 MUST 以 insert-only 向同一 Bucket 和前缀提交。回源上传器 MUST 在持有本机对象锁时重新检查三个键，且按 archive、`.ref`、`.sha256` 顺序提交。失败 MUST 保留远端对象。写入结果未知 MUST 返回失败。
- 已有完整键族和回源后完整键族 MUST 使用原接收链路，包括对象哈希与大小、归档 SHA256 和 zstd/tar 校验。
