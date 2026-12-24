# GitHub 公开发布

GitHub Actions 的 `.github/workflows/build.yml` 是三个产品的主构建入口。Sync 镜像先发布到 `ghcr.io/ivlb/xfer-sync` 并核对完整提交和 digest。独立的 `.github/workflows/mirror-hub.yml` 在主工作流结束后检查同次运行的 GHCR 发布 job；即使 Web 部署失败，只要镜像发布成功就可继续同步。镜像同步失败不会阻止 Web 部署，可用 `gh workflow run mirror-hub.yml -R ivlb/xfer -f run_id=<原 Xfer build run ID>` 单独重试。

镜像同步仅接受 `ivlb/xfer` 的已完成 `main` push，核对上游运行、发布 job、GHCR 镜像的完整 revision、平台及来源，再用不可变 digest 复制到 `hub.vlb.cn/public/vlb/xfer-sync:dev-<SHA7>`。目标标签若已有不同 digest 就停止；成功后在镜像工作流摘要记录源和目标 digest。当前公开仓库没有可信发布标签，正式标签的镜像同步需在标签保护和来源校验设计完成后另行启用。

配置 GitHub Actions 变量 `HUB_HOST=hub.vlb.cn`、`HUB_USER`，以及仅供 `hub-mirror` environment 使用的 Secret `HUB_PASSWD`。镜像步骤拒绝其他 HUB_HOST；Hub 目标仓库应限制为该身份可写并保护已有标签不可变。为 `main` 配置审查保护，为 `hub-mirror` 和 Web 的 `production` environment 配置分支限制和所需审批。GitHub Secret 与本机 Wrangler 登录各自独立；本机能列出部署历史不证明 Actions Secret 的值或权限可用。

## 首次公网发行的阻塞

`scripts/stage-web.py` 会在部署前验证 GitHub Relay 和 Sync 正式 Release 的原始文件及 SHA256。缺失时必须保持部署失败，不能把旧 Sync 1.3.2 归档标成 3.0.0，也不能改用未发布的分支候选。

当前公网 `xfer.vlb.cn/releases/0.3.0/` 的四个 Relay 归档及配套 `.sha256` 均与 `scripts/legacy-web.sha256` 一致，包内 `release.json` 指向公开提交 `5c10e5a82a932cd3636b5405822151806d08cfe3`。公开仓库没有 `relay-v0.3.0` 标签。该历史提交只有 `.github/workflows/check.yml`：标签 push 可能触发 `verify`、`web-build`、`relay-package` 和 `sync-image` 预览构建，其中 Relay 产物是 `0.0.0-ci.<SHA>`，不能代替八个 0.3.0 原件；它没有正式发布 `build.yml`。

经发布审批后，用一个仅含原版八文件的目录执行以下受控补发步骤：

```sh
python3 scripts/publish-original-relay.py /path/to/original-eight-files
python3 scripts/test-publish-original-relay.py
git fetch origin 5c10e5a82a932cd3636b5405822151806d08cfe3
git tag relay-v0.3.0 5c10e5a82a932cd3636b5405822151806d08cfe3
git push origin refs/tags/relay-v0.3.0
# 从受限凭据渠道提供 RELEASE_TOKEN，再运行：
python3 scripts/publish-original-relay.py --publish /path/to/original-eight-files
```

推送前核对远端标签仍不存在、目标提交公开且等于原件元数据；若标签已存在，不再执行 `git tag` 或推送，而是核对其指向。补发脚本再次校验八文件和轻量标签的精确提交，复用现有 Release 发布器创建草稿、只续传缺失附件、拒绝冲突或已发布却缺附件的状态，最后对八个匿名下载逐字节读回；非零后核查 Release 状态，再用同一批字节重跑。脚本不会创建标签或重建 0.3.0。发布完成后检查标签触发的历史预览 CI，并核对 GitHub Release 的 latest 指向。

Sync 的已审源码是 `e921bb0d0d288699a3a32a33ce66d87952d7edad`，版本为 3.0.0；`sync-v3.0.0` 必须指向这个提交，不得指向本次脚本候选或拿公网旧 1.3.2 文件冒名。由该提交的现有标签工作流构建并发布 3.0.0 归档与 GHCR 镜像，逐项核对提交、SHA256 和 digest。待 Relay、Sync 两套正式下载均能匿名获取，再重跑 Web 部署；部署脚本先保存旧站文件和活动 Worker 版本，部署后逐文件校验，失败时只回滚它确认属于本次的版本。
