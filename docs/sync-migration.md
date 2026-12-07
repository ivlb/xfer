# Xfer 单仓本地迁入

基线 `2d004bc5a61cfd23d0fe79a4fd46ac613a7e80a0`，新分支 `Lybeen/xfer-sync-monorepo`；原 `Lybeen/xfer-brand-aistd` 分支保留。Sync 唯一来源是 Registry Sync 固定提交 `a24a37efe49cd9ae5ca5bcdf1d1a4a50c3ac19d4`，源仓只读。

## 布局与身份

| 目录 | 产物 | 构建与验证 |
| --- | --- | --- |
| apps/relay | xfer CLI，根 github.com/qiniu-kit/xfer 模块 | 根 make check build；make install；make web-release VERSION=... |
| apps/sync | registry-sync 1.3.1，独立 Go module / OCI 镜像 | 根 make sync-setup sync-check sync-test-race sync-build sync-image |
| apps/web | Xfer 官网、xfer 安装器、预览包 | 根 make web-build；输出 apps/web/dist |

Sync Go 模块直接位于 apps/sync；contracts/deploy/tests/scripts 与应用一起迁入，避免与 Relay 路径及根锁冲突。改动仅含相对路径、脱敏端点、构建标签与本地验收适配，保留原运行命令、端口、SQLite 迁移、通知模板和 HTTP 契约。旧 CLI 的 Go package identity 仍在安装器的识别白名单，允许升级/卸载旧包；源码构建及版本注入全部使用 apps/relay。历史设计稿/OpenSpec 与已锁定标准保持历史来源描述，不进行机械改写。

官网构建保留 dist 中已跟踪的历史安装包及资源，避免 Vite 清空已有预览发布资产；这不授权部署。官网包与 Sync 镜像分别由 web-release 和 sync-release-image 人工调用；CI 仅验证。人工镜像发布脚本仍有稳定版本推送后的 latest 更新行为，本次不调用。

## 纳入和排除

完整列表来自固定提交 git ls-tree，见 [逐文件清单](sync-import-manifest.json)。纳入全部模块源码/测试、go.mod/go.sum、VERSION/CHANGELOG、通知金样、契约/fixtures、Compose、部署示例、脚本和运行说明。原批准卡片 payload 经过域名脱敏后作为 tests/fixtures/approved-feishu-card.json，只有布局对比用途。

排除源仓 .git、旧 AISTD 快照、发布和运行证据、原 CI 发布编排、主机配置/任务元数据。source_providers.py 依赖源仓旧提交历史，未迁入；保留 Go provider/schema 迁移测试、schema 验证及当前运行/容器 E2E。根 GitHub CI 取代源 CI 适配器，只触发验证，不发布/部署；其它 CI 厂商的原私有 runner 编排不迁入。无项目 LICENSE/COPYING/NOTICE，见 [授权缺口](../apps/sync/SOURCE.md)，没有擅自补发许可。

## 可复现验收

```sh
aistd doctor --dir .
make check build web-build
make sync-setup sync-check sync-test-race sync-build
make -C apps/sync test-publish test-e2e
make sync-image LOCAL_IMAGE=registry-sync:1.3.1-xfer-local
REGISTRY_SYNC_TEST_IMAGE=registry-sync:1.3.1-xfer-local make sync-test-container sync-test-notification
```

容器 E2E 使用随机 Compose project、loopback 端口与隔离卷，实际 Docker push 到本地 Zot，并从目标读回 digest/blobs，覆盖失败重试、重启、备份恢复及目录锁。通知 E2E 用新镜像正常 serve/outbox 路径同步两目标，通过一次本地 HTTPS 捕获，检查 SQLite notifications=sent，并与已批准卡片布局规范化比较。它只允许本地捕获，无真实群发送或读取外部秘密的入口。

本地验收命令、退出码、完整最终提交 SHA、镜像 identity/platform 和三产物报告保存在 `dist/sync-migration-evidence/`；容器、队列及卡片证据在 `apps/sync/artifacts/`。这些是本机执行证据，按忽略规则不提交运行数据。源新文件用固定版本 Gitleaks 扫描，并检查私有域名/绝对机器路径；锁完整性由 doctor 及 Git diff 双重检查。

未授权范围：push/PR/合并、远程镜像发布、公开源码、真实通知群、生产或云 Registry、真实 Kodo。没有以旧 1.3.1 镜像代替新候选镜像验收；没有主张其它 CPU 平台或飞书客户端真实视觉渲染已经验证。
