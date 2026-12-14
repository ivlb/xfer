# 配置与 webhook 契约

- CONFIG_VERSION 1 的目标可选字段 `PATH_MODE` 接受 `preserve` 或 `dot_flatten`，默认为 `preserve`。`COLLISION_POLICY` 接受 `conflict` 或 `last_write_wins`，默认为 `conflict`。先去前缀，再替换仓库斜杠，然后加目标前缀，并校验 OCI 仓库。tag 和 digest 保持原值。
- 同一目标 tag 的竞争策略须均显式启用 `last_write_wins` 才可覆盖。新事件以持久入库序号排序。成功受理仍返回 202，同一事件重放保持既有 200/409。存在未确认的 PUT 时，受影响的资源可重放并返回 503 `storage_unavailable`。
- 手动重试保留既有子批次幂等读回，只复制当前归属的失败目标。后台观察和 digest-only 事件只修复有有效 tagged 受理归属的目标。过期任务终结为 superseded。已完成批次保留历史结果。
