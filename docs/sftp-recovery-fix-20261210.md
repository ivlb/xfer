# SFTP 恢复发布完整性修复与本地复验

状态：独立报告中的 P2 已修复并完成运行自检；等待协调者安排独立确认，不代替确认结论。仅本地候选，没有 push、部署、公网发布或真实云数据写入。

## 固定源码与制品

- 原审查 HEAD：`6a10cebe0676b0bc242aa149baeb0b36d0c69462`；报告 `/tmp/xfer-security-review-task79/REPORT.md`。
- 修复及新候选源码：`8f3928ebeb334705c25c5d3e29490df3d9900de0`。
- 含最终 CLI 回归脚本的冻结 SHA：`be35770bace1f93becaaa1fcff0fec8d92ff2039`。相对修复提交仅纠正测试入口，不改变运行代码；报告和证据随后独立提交。
- 新 Relay 固定版本：`0.1.0-local.20261210.3`，四平台包位于 `dist/releases/0.1.0-local.20261210.3/`，有 `release.json` 和 SHA256。包内源码身份为上述修复提交，构建时间 `2026-12-10T15:17:53Z`；`relay-runtime-drift.diff` 为空，确认最终运行源码未漂移。Go 构建的 `vcs.modified=true` 来自保留的网页 dist，不表示包来自另一份运行源码。
- HTTP 主预览仍为 **http://127.0.0.1:4174/**，Python PID 62557，目录 `/tmp/xfer-bilingual-preview-20261208`；既有 4173、5173 服务未停止。
- 页面默认下载、安装器、构建默认版本、README 和开发指南均改为 `.3`；安装命令仍是随 origin 生成的一行 `curl -fsSL http://127.0.0.1:4174/install.sh | sh`。
- 原 `.2` 的固定目录与 Sync 镜像归档未覆盖，前后哈希一致。`.2` 仅保留历史证据，不能视为完整性修复的回退候选。原预览完整备份在 `/tmp/xfer-preview-before-local3-20261210`，保留目录中原有全部资源。
- Sync 源码无任何改动；`sync-source-drift.diff` 为空，继续保留原镜像 `xfer-sync:1.3.2-local.20261210.1`，没有重新构建或运行 Sync 验收。

证据目录：`docs/evidence/sftp-recovery-20261210/`。`integrity-fix.diff` 是本次运行代码与 Go 回归变更，`full-followup.diff` 包含全部源码、测试及版本默认值变更；`artifact-checksums.json` 记录本地、web dist 和 HTTP 目录共 12 份四平台固定包及元数据。

## 最小修复与失败路径

首次上传保持原有暂存、校验、对象发布与不覆盖硬链接路径。仅在 `Store.Put` 发现已有相同摘要/类型的 manifest 时，复用 `Get` 的配置根目录、父路径和普通文件校验，再用既有 `artifact.Digest` 读取保留 payload，核对 SHA256、当前输入大小及旧 manifest 大小，验证通过才调用原来的 `publishFile`。

普通篡改或大小不符返回 `CHECKSUM_MISMATCH`；符号链接或目录返回 `INVALID_PATH`；缺失 payload 返回 `NOT_FOUND`；读取/关闭错误返回受控 `INTERNAL`。失败不发布原始文件、不删除完整对象、不覆盖同名文件，管理员从可信副本修复后可用原 `put --key` 重试。`upload` 的同名对象预检保持原样，已有 manifest 即返回 `CONFLICT`，不会把恢复作为隐式覆盖。

恢复需要重新读取远端完整 payload，较原路径多一次校验读取。这是确认实际内容的必要成本；没有增加依赖、配置、存储格式或删除/覆盖能力。专用服务器目录由受信管理员维护；持续恶意服务器在校验后替换文件的竞态不在本轮验证范围。

## 实际命令与退出

以下命令从工作区根执行，日志均在证据目录。只有明确标为缺陷复现的退出 1 属于预期失败。

| 命令 | 实际退出 | 证据与结论 |
| --- | ---: | --- |
| `go test -count=1 -v -overlay /tmp/xfer-security-review-task79/overlay.json ./apps/relay/internal/storage/sftp -run '^TestReview'`，修复前 | 1 | `before-overlay.log`；原报告的普通篡改与符号链接均复现，完整对象/冲突对照通过 |
| `go test -count=1 -race -v ./apps/relay/internal/storage/sftp ./apps/relay/internal/cli` | 0 | `relay-race.log`；包含八项新回归、目标冲突保留和并发恢复；既有路径、取消、30 秒超时及并发发布回归通过 |
| `go test -count=10 -race ./apps/relay/internal/storage/sftp -run 'TestSFTP(RetryValidatesRetainedPayload\|PublishConflictRetainsRecoverableObject)$'` | 0 | `recovery-race-repeat.log`；恢复及竞争回归重复十次 |
| `make check` | 0 | `check.log`；格式、Shell、vet、根 Go 模块测试和安装器生命周期通过，不包含独立 Sync 模块 |
| `VERSION=0.1.0-local.20261210.3 PLATFORMS='darwin/amd64 darwin/arm64 linux/amd64 linux/arm64' make web-release` | 0 | `package.log`；四平台全新固定包，不覆盖 `.2` |
| `XFER_RELEASE_BASE_URL=http://127.0.0.1:4174/releases make web-build` | 0 | `web-build.log`；保留旧 dist 资源，更新默认候选后复制到运行中 HTTP 目录 |
| `python3 apps/web/scripts/test-release.py --base http://127.0.0.1:4174 --version 0.1.0-local.20261210.3 --commit 8f3928ebeb334705c25c5d3e29490df3d9900de0 --directory /tmp/xfer-sftp-recovery-local3` | 0 | `release-http.log`；四平台 HTTP、SHA256、归档成员、文件架构和元数据；Darwin amd64 实际单行安装、version、doctor |
| `python3 apps/relay/scripts/test-first-use.py --installed-binary '/tmp/xfer-sftp-recovery-local3/bin space/xfer'` | 0 | `relay-installed.log`；真实 HTTP 安装 CLI 与隔离 SSH/SFTP，八项恢复、摘要、文件名收发、旧调用、同名拒绝、路径、取消和超时 |
| `python3 apps/web/scripts/test-path-http.py http://127.0.0.1:4174` | 0 | `path-http.log`；已有 PATH、新 Bash、既有 profile、Zsh、未知 shell 五项，父 PATH 不变和新终端可用 |
| `python3 docs/evidence/sftp-recovery-20261210/browser-release.py 7701d729-fb35-41ee-bc38-d1d75c380cf2` | 0 | `browser-release.log`；中英 1440×900 与 390×844，16 次下载点击、4 次单行安装命令实际剪贴板比对、`.3` 标签/URL/无整页溢出/无控制台错误 |

真实 CLI 八种恢复分别为：完整、同长度篡改、截短、追加、根外同内容 symlink、目录、缺失 payload、旧 manifest 大小错误。七项异常均返回受控错误且不产生原始文件；保留 manifest 未修改，修复保留对象后全部可重新发布和下载，SHA256 与原始输入一致。异常对象不会因本次失败被自动清除，根外文件不变。正常上传后的服务器文件是可直接读取的普通文件。

四张 `install-{zh,en}-{1440,390}.png` 已实际打开检查。仅版本默认值改变，没有改 HTML/CSS、交互或 Sync 指南；此前 76 次复制、配图与其余页面交互证据继续保留在 `candidate-20261210-resume/`，不能把本次局部复验计作重新完成全部页面验收。

首次 CLI 脚本误用 `upload` 测恢复，被现有同名预检拒绝；改为报告要求的 `put --key` 后通过，并额外保留 `upload` 同名拒绝断言。首次浏览器脚本对同页 hash 导航和下载回执字段的假设错误，分别补充刷新并按真实 `filename/origin` 回执断言；失败日志以 `*-attempt.log` 保留，最终以表内日志为准。这些测试修正没有修改运行代码或覆盖 `.3` 包。

## 保留、恢复与未验边界

所有验证进程均已退出，临时 SSH fixture 由 finally 清理；没有后台脚本继续修改工作树或自动部署。保留既有 dirty 网页 dist、新 `.3` 包、HTTP 服务、旧 `.2` 与 Sync 制品。源码和证据按具体路径提交，未使用 `git add .` 或清理/reset。

再次复验可直接执行表内 race、CLI 与 HTTP 命令。预览故障可比较保留备份，或从 `apps/web/dist/` 恢复当前 `.3` 页面；不要删除 `objects/`、任务数据、Sync 队列或用户配置。安装器先完成包、摘要和版本校验再替换已有二进制；四平台下载仍能通过固定 `.3` 路径获取。`/tmp` 不是持久备份，项目内 `dist/releases/` 与已提交证据是保留入口。

本轮原生执行为 Darwin amd64；其余三平台只交叉编译、核对包架构/元数据/HTTP/SHA256，没有新增原生硬件或 Linux 仿真执行证据。SSH 服务是实际握手与 SFTP 子系统的隔离协议 fixture，不是系统 OpenSSH 或真实远端平台。未验证不支持硬链接的真实服务、敌对服务器竞态、真实云平台或公网下载；未改动、重跑 Sync，也未重新执行其余页面的完整视觉/配图/19 条复制验收。最终放行仍需独立数据完整性确认。
