# 双入口与版本

两个 Actions 工作流独立于原 verify 工作流。PR 和非发布分支的手动运行只构建 linux/amd64；main push 或 main 手动运行发布 dev-<7位SHA>，版本标签 v3.0.0 或 sync-v3.0.0 发布 3.0.0 与 latest。版本标签必须与 apps/sync/VERSION 相同。GitHub 使用 GITHUB_TOKEN 和 packages:write，Gitea 使用已配置的 Hub 凭据。两边声明发布并发约束，实际 Gitea 支持需在部署实例确认，保留 full SHA、version、source 的 OCI labels。

脚本共享构建与远端核验逻辑。只有明确缺失 manifest 才构建，不将认证、超时或网络失败解释为缺失。已有标签只有平台、完整 revision 和版本匹配才能复用。构建后按 digest 验证，正式 latest 指向已验证 digest。Registry 没有通用 tag CAS，CI 序列化只覆盖本平台工作流，跨平台或外部发布者仍依赖 Registry 不可变标签保护。

所有登录使用私有临时 Docker 配置，日志不暴露 token。GitHub 校验仓库 ivlb/xfer，Gitea 校验当前仓库 hlb/qiniu-kit，迁移仓库时需同步更新边界。Gitea checkout 参考 Lumimax，只为当前 SHA fetch，认证 header 不持久化。

更名、环境变量、指标和数据卷的 3.0 升级约束沿用统一命名说明。功能测试交给用户；现有 verify 工作流独立保留。本轮不推送源码、不触发远端构建、不部署。
