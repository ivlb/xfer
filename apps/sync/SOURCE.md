# 来源与授权边界

迁自 Registry Sync 固定提交 `a24a37efe49cd9ae5ca5bcdf1d1a4a50c3ac19d4`，以 `git ls-tree -r` 和 `git archive` 只读取材。保留模块名 `registry-sync`、1.3.1 VERSION/CHANGELOG、二进制及 OCI 身份、通知模板与存储/HTTP 契约；原作者与历史归属不因目录迁移而改变。逐文件纳入/排除清单见仓库根 `docs/sync-import-manifest.json`。

源提交未包含 LICENSE、COPYING 或 NOTICE，未发现明确的项目授权文本。本次仅为已授权的本地仓库整合，不添加或推定开源许可，不授权公开源码或再分发。Go 依赖的许可仍分别归其上游所有；go.mod/go.sum 保留原样。本地构建不等于取得第三方再分发许可。

源仓 AISTD 快照、发布及运行证据、机器配置未迁入。既有飞书卡片批准 payload 仅经域名脱敏作为测试 fixture 迁入，不作为当前运行证据；本次验收使用新候选镜像和本地捕获，不发送真实群消息。
