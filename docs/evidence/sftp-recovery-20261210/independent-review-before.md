What this change does: 本候选给 SSH 文件上传增加服务器原始文件硬链接，同时保留私有 manifest/payload 布局供校验和旧客户端读取。安装器为默认 Bash/Zsh 保存 PATH；新 Sync 候选允许省略管理和指标功能，同时保留 Webhook 鉴权及独立 API 客户端权限。

独立只读审查结果：发现 1 个可重现的 P2 缺陷，建议修复后再放行该候选。现有受影响测试和正常首用流程通过，不能覆盖或抵消该失败恢复缺陷。

## 固定审查对象

- 工作区：`/Users/macadmin/orca/workspaces/xfer/xfer-install-copy-fix`。
- 基线：`25941a395d5ed75e25fa00bdd134a9ca5195d0ec`。
- 源码冻结：`6b588b8c3045e4c53acdfe6132df29d7ead6ec2c`。
- 本次实际 HEAD / 证据提交：`6a10cebe0676b0bc242aa149baeb0b36d0c69462`。
- 逐个比较基线到冻结提交的 33 个变更路径，当前源码与冻结对象逐字节一致，未发现源码漂移。HEAD 后续仅含证据和报告。
- Relay 已发布本地归档源码：`9134e6d74fc300e86f765a7e95f601194e9e5005`，版本 `0.1.0-local.20261210.2`；本次运行 Darwin amd64 归档中的实际二进制。四平台归档 SHA256 均匹配已提交证据。
- 新 Sync 实际运行镜像：`xfer-sync:1.3.2-local.20261210.1`，ID `sha256:c4ddc36a47507feeb4f885a49b5d91659549a000acaede212c2b31c51b77e236`，linux/amd64，配置用户 `65532:65532`。归档 SHA256 为 `b1561965666a4a4f9074f19828eaa26b4698aae98a221cc2132064dbf34c4453`，归档 manifest 内配置摘要与运行镜像 ID 相同。
- 旧镜像：`hub.vlb.cn/public/registry-sync:1.3.1@sha256:2ec8484e6b2d480369c38cd6e7d7a425bb913795059c27cba103b4ad1ae1daa8`；本地配置对象 ID `sha256:cd3bd356bbeb66fcbee5647f8719020a1c6fc98fef458853be2dd2e60e517e3d`。
- 入口先读 `docs/first-use-delivery-20261210-local2.md`、`docs/evidence/candidate-20261210-resume/security-review.diff` 和 `full-source.diff`；继续追踪相关 SFTP、App/CLI、安装器、Sync config/HTTP、镜像示例和既有测试，没有开展无关仓库审计。
- 所有新增脚本、日志和报告只在 `/tmp/xfer-security-review-task79/`。没有修改代码、更新 dist、重新打包发布资产、push、deploy 或使用云凭据；原 dirty 网页生成资产保留。

## Must fix

1. **[P2] 恢复旧对象时，未经 payload 路径与摘要验证便发布原始文件并报告成功** (`apps/relay/internal/storage/sftp/sftp.go:236-238`，实际链接在 `:142-145`)。

   - **What this is:** 首次对象已发布但原始文件硬链接失败时，管理员可保留旧对象并用同一 `put` 命令重试。`Stat` 仅验证目录和 manifest，重试分支仅比较 manifest 中的 digest/kind，随后直接硬链接已有 payload。
   - **Problem:** 只要保留对象的 payload 被改写，或被替换为指向配置根目录外文件的符号链接，重试就会发布错误内容，并把本地原文件摘要作为成功结果返回。真实隔离 SSH/SFTP 和候选归档 CLI 均已复现；符号链接案例的原始文件是普通文件，且与根目录外文件拥有同一 inode。它绕过了已有 `Get` 对 payload 的 `safe(..., false)` 检查：同一对象随后的 `get` 分别返回 `CHECKSUM_MISMATCH` / `INVALID_PATH`。
   - **Fix:** 在复用旧对象并发布之前，验证保留 payload 为根目录内普通文件、size 和 SHA256 与当前期望 manifest 一致；失败返回受控错误并保留数据。保留现有不覆盖 Link 行为，不用删除完整对象来绕过冲突。增加这一恢复分支的篡改/符号链接回归即可，无需新抽象。
   - **If we skip it:** 操作者获得虚假的上传成功和摘要，服务器原始文件实际是另一份内容；在支持跟随源链接的 SFTP 实现中还会把配置根目录外文件引入原始文件名。此复现需要服务器同账号/管理员先能改变私有对象，未证明无认证攻击者可修改对象，也不声称越过服务器 OS 用户权限。

### 复现步骤与实际结果

运行完整、独立的 CLI 复现脚本：

```sh
python3 /tmp/xfer-security-review-task79/repro_cli.py
```

脚本用仓库既有 fixture 建立只接受临时密钥的 loopback SSH/SFTP，配置和文件均在临时目录；从现有归档解出的候选 CLI 执行以下序列：

1. `xfer put source.txt --key regular-tamper.txt --json`，退出 0。
2. 删除服务器原始文件，保留 manifest，改写 `objects/<base64 key>/payload`。
3. 重跑相同 `put`，退出 0、`status=succeeded`、报告原文件摘要；原始文件实际为 `tampered retained payload`。
4. `get` 同 key，退出 1、`CHECKSUM_MISMATCH`，没有生成本地目标。
5. 独立 key 重复该过程，把 payload 换成指向 fixture 中根目录外 `outside.txt` 的 symlink。
6. 重跑 `put` 仍退出 0、`status=succeeded`；原始文件不是 symlink，`samefile(outside)==true`，内容与成功报告摘要不符。
7. `get` 此 key，退出 2、`INVALID_PATH`，没有生成本地目标。

`cli-repro.log` / `cli-repro.json` 保存命令和返回。复现脚本自身退出 0 表示缺陷已稳定复现，不表示产品行为通过。

另外用 Go `-overlay` 在临时文件附加回归，无仓库文件写入：

```sh
go test -count=1 -v -overlay /tmp/xfer-security-review-task79/overlay.json ./apps/relay/internal/storage/sftp -run '^TestReview'
```

真实 go test 退出 **1**：`TestReviewRetryValidatesLegacyPayload/regular-tamper` 和 `/symlink` 失败。`TestReviewRetryIntactLegacyObject` 及 `TestReviewPublishConflictRetainsLegacyObject` 通过；后者在上传读取期间创建同名外来文件，确认发布失败不覆盖外来文件、完整旧对象仍可读取，移除冲突文件后可恢复。

## 已确认的边界

| 范围 | 静态及本次运行结论 | 主要路径 |
| --- | --- | --- |
| 首次 SSH 发布 | 上传完毕校验后才 rename 私有对象，再使用不覆盖 hardlink 发布原始文件；0600 原始文件、同名冲突、并发发布、不同目录收发均通过 | `apps/relay/internal/storage/sftp/sftp.go:226-315`；`apps/relay/internal/cli/cli.go:271-299` |
| 路径与读取 | traversal、根/父目录/payload symlink 被拒；读取篡改 payload 校验失败不留下本地目标；这是正常读取路径的证据，不能推导恢复发布安全 | `apps/relay/internal/storage/sftp/sftp.go:152-208`；`apps/relay/internal/app/app.go:183-249` |
| 旧布局与失败 | 带路径旧 key 继续使用原布局；完整旧对象读取/恢复通过；SIGINT 130、30 秒无进展失败、同 key 重试通过；链接发布时目标冲突不删完整对象 | `apps/relay/internal/storage/sftp/sftp_test.go`；临时 overlay 对照测试 |
| 安装器 | 默认安装 0755 二进制、非 Xfer 与目标 symlink 保护、版本校验、升级/回退/卸载、配置保留通过；PATH 幂等，已有 PATH 不改启动文件；新交互/登录 Shell 可运行，父 Shell 不变 | `apps/web/public/install.sh:18-27,95-169` |
| Shell 写入 | `.bashrc` / `.zshrc` symlink 保持原样，链接目标字节不变；ZDOTDIR 不写；启动路径是目录时只提示部分完成；新普通配置在默认 umask 下为 0644，无令牌内容 | `apps/web/public/install.sh:130-168`；`installer-boundaries.log` |
| 省略路由 | 没 admin 且没 clients 时批次 API 404；省略 metrics 时 404，无/错误/Webhook 令牌不改变结果；健康检查 200 | `apps/sync/internal/httpapi/http.go:144-170` |
| 显式密钥 fail-closed | 候选实际镜像 `check` 对 admin/metrics 引用但未提供值、非法 token、复用 Webhook 密钥均退出 1；单独 HUB_TOKEN 的页面原样配置退出 0 | `apps/sync/internal/config/load.go:172-198`；`image-examples.json` |
| 独立 clients | admin 关闭时 reader 可读，retry 得 403，未配置的 admin token 401；既有更全面 API 客户端权限及 token 互异测试在 race 测试中通过 | `apps/sync/internal/config/load.go:267-297`；`apps/sync/internal/httpapi/batches.go:34-91` |
| Webhook | 真实服务 Zot/Harbor 无/错误令牌均 401；Zot 2.1.23 真 HTTP sink 投递后复制到另一 Zot，manifest 与 config blob 字节一致 | `apps/sync/internal/httpapi/http.go:69-81`；`sync-minimal/` |
| Harbor | Default / CloudEvents 两种官方样本对真实候选 HTTP 返回 202，并出现已处理事件日志；本次没有实际 Harbor 服务或 UI，不能把它当真实 Harbor 部署验证 | `apps/sync/tests/e2e/minimal.py:119-131` |
| 新旧示例与镜像 | 源码页面示例只匹配本地候选归档；旧 1.3.1 文档保留三个不同令牌及 registry 登录；实际旧镜像用新最简配置退出 1、用旧完整配置退出 0；全程 `--pull never --network none` | `apps/web/src/main.js:4-53`；`apps/web/public/guides/sync-1.3.1.md:3-82` |

本次假定项目文档所述负载：Relay 使用受信管理员准备的专用目录、普通客户端与并发上传；Sync 单实例和独立队列卷。不把恶意服务器/持续恶意路径替换的竞态当作本次额外发现；上面的 payload 问题没有依赖竞态。

## 本次运行命令及真实退出

| 命令（相对工作区根目录，标注例外） | 退出 | 日志 |
| --- | ---: | --- |
| `go test -count=1 -race ./apps/relay/internal/storage/sftp ./apps/relay/internal/cli` | 0 | `relay-race.log` |
| `go test -count=1 -race ./internal/config ./internal/httpapi`（cwd `apps/sync`） | 0 | `sync-race.log` |
| `make installer-check` | 0 | `installer.log` |
| `REGISTRY_SYNC_EVIDENCE_DIR=/tmp/xfer-security-review-task79/sync-minimal python3 apps/sync/tests/e2e/minimal.py` | 0 | `sync-minimal.log`、`sync-minimal/commands.log` |
| `python3 apps/relay/scripts/test-first-use.py --installed-binary /tmp/xfer-security-review-task79/xfer` | 0 | `relay-installed.log` |
| `python3 apps/web/scripts/test-path-http.py http://127.0.0.1:4174` | 0 | `path-http.log` |
| 临时 HOME 的四项 shell 负例，脚本 `extra_checks.py` | 0 | `installer-boundaries.log` |
| `python3 /tmp/xfer-security-review-task79/image_examples.py`；内部 7 项镜像 check 期望依序 0/1/1/1/1/1/0 | 0，逐项符合预期 | `image-examples.json` |
| `python3 /tmp/xfer-security-review-task79/repro_cli.py` | 0，表示缺陷已复现；产品重试实际退出 0 | `cli-repro.log` / `.json` |
| 上述 overlay `go test ... -run '^TestReview'` | **1**，两个新增断言失败、两个恢复对照通过 | `retry-reproduction.log` |

真实 Zot 本次镜像 manifest digest：`sha256:c7dbde095086d27f4b4729001031c1cba829dc894644bc2dbfb28c3aefa433ed`。隔离项目内部网络无宿主端口、镜像不拉取；创建的容器、网络和独立队列卷已由测试 finally 清理，未连接真实云仓库。

## 未验项与剩余风险

- 没有重跑网页视觉、剪贴板和键盘测试；本任务仅审查安全与相关运行边界。未做全仓库 test/vet，已运行相关包完整 race 测试和首用脚本。
- 未使用真实 SSH 主机/系统 OpenSSH、不支持 hardlink 的真实 SFTP 服务或敌对服务器；hardlink 不支持分支静态为受控失败，实际运行验证覆盖目标冲突及保留对象恢复。
- 未运行真实 Harbor 部署/UI、ACR/TCR、Kodo 或任何真实云访问；未验证公开 Registry 当前拉取权限、发布与生产。旧公开版本测试仅使用现有本地缓存。
- 本轮只在 Darwin amd64 原生运行 CLI，Sync 在现有 linux/amd64 Docker 环境；其余三平台仅检查既有归档哈希，未新增原生硬件执行证据。
- 修复发现 1 后应使用新候选版本重新构建并验证，不覆盖已有固定包；本审查没有实施修复。

Verdict: fix 1 first.

Not checked: 上述真实远端、生产、跨平台硬件与不支持 hardlink 的真实服务；当前必须先解决恢复发布绕过 payload 校验的问题。
