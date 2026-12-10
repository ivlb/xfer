# Xfer 暂停记录

- 暂停生效确认：2026-12-10 21:20:18 Asia/Taipei；21:24:10 再次只读确认无本任务构建或测试进程。收到指令后未开启新验收、实现或部署，仅保存本记录和既有证据。
- 工作区：`/Users/macadmin/orca/workspaces/xfer/xfer-install-copy-fix`。
- 分支：`fix/xfer-first-use-zh`；HEAD：`d60916f5ab776af51df40f2b8e6ce0ec4b0afa15`。
- Relay/安装/首批网页源码：`9134e6d74fc300e86f765a7e95f601194e9e5005`；Sync 安全配置源码：HEAD。均未 push。
- 工作树为 dirty，未清理、重置、暂存或提交剩余内容。完整列表保留于 `evidence/candidate-20261210-2/pause-status.txt`，包括新版最简 Sync 网页、旧 1.3.1 兼容说明、浏览器测试调整、dist 归档及全部证据。

## 保留的服务与制品

- 主预览：`http://127.0.0.1:4174/`，Python PID 62557，目录 `/tmp/xfer-bilingual-preview-20261208`。保持既有进程运行，不由本任务新建终端承载。
- 既有 Node 预览：127.0.0.1:4173（PID 73975）、127.0.0.1:5173（PID 98937），均保持原样。
- 预览旧内容备份：`/tmp/xfer-preview-before-local2`；更早备份未清理。
- Relay 四平台固定包：`dist/releases/0.1.0-local.20261210.2/`，HTTP 副本在主预览的同名 releases 目录；下载和解包副本在 `/tmp/xfer-candidate-20261210-2/`。二进制元数据固定 Relay 源码 9134e6d。
- 新本地镜像：`xfer-sync:1.3.2-local.20261210.1`，image ID `sha256:c4ddc36a47507feeb4f885a49b5d91659549a000acaede212c2b31c51b77e236`，revision 标签为完整 HEAD。
- Sync 镜像归档与校验：`dist/releases/xfer-sync/1.3.2-local.20261210.1/`，HTTP 副本已保留。原始常规 Docker 构建依赖下载 EOF 失败；候选使用本机 Go 1.27.4 缓存交叉编译、同等 scratch/non-root 形态构建，命令及 Dockerfile 已留存。
- Sync 临时隔离 Compose 在验收脚本失败后的 finally 中已自行清理；暂停时无本任务 Sync 容器运行。没有为恢复而重建服务。

## 已完成与证据界限

- `make check`、Relay 定向 race、HTTP 四平台 SHA256/元数据、Darwin amd64 原生安装和已安装候选的隔离 SSH/SFTP 首用验收通过；见 `check-final.log`、`relay-race.log`、`release.log`、`relay-installed.log`。
- 两客户端不同工作目录使用文件名收发、相同摘要、服务器原始文件可读、同名拒绝、旧对象读取、路径/链接/篡改/取消/超时保护均有自检。安装 PATH 已有/缺少、持久 Bash 配置、新交互 Shell、未知 Shell 不改配置见安装检查日志。
- Linux amd64 在既有 VM 容器中运行通过；Linux arm64 使用既有 binfmt 仿真，非 ARM 硬件。Darwin arm64 完成选包/校验和 CPU 拒绝后的旧程序保留，未在 ARM Mac 原生运行。
- `make sync-check` 与 HTTP/config 运行测试通过：省略路由 404、启用后鉴权、缺失/重复密钥拒绝、独立 API_CLIENTS 保留有限权限。安全 diff：`sync-security.diff`，尚未独立安全审查。
- Sync 新镜像的仅 HUB_TOKEN 隔离 Compose 已启动至 healthy，但随后 `docker compose port` 返回 `invalid IP:0`，脚本在首次 HTTP 请求前退出；真实 Zot 事件复制、Harbor HTTP fixture 与端到端默认鉴权尚未完成，不得报告通过。见 `sync-minimal.log` 和 `sync-minimal/commands.log`。
- 浏览器英文残留检查无中文；390px 当时 document scrollWidth=390，两幅图 naturalWidth=760。最新完整浏览器验收仅完成中文桌面四个下载点击，随后复制状态断言失败；尚未完成本轮中英桌面/390px 全量复制和截图。见 `browser-locales.log`。已有 Harbor 示意图观察截图已保存，不能代替最终验收。
- Harbor 2.14、Zot 2.1.23 配图保留 drawio 源与 SVG；本机 drawio wrapper 目标缺失，使用技能的 diagrams.net 浏览器回退渲染，未冒充产品截图。未运行本轮真实 Harbor 平台验收。
- 公网只读核查返回 Basic challenge，无匿名 Bearer realm/service/scope，两个镜像名的公开固定标签均未证实；未据此断言标签不存在。见 `public-sync.jsonl`。

## 恢复入口（仅在重新授权后执行）

```sh
cd /Users/macadmin/orca/workspaces/xfer/xfer-install-copy-fix
git status --short
git log -2 --oneline
# 阅读本记录、sync-security.diff 和失败日志，先修复隔离端口与浏览器验收问题。
# 协调者安排独立安全审查；本任务未发起后台审查或自动接续。
# 如既有 HTTP 进程已退出，可在获准恢复后重启，当前不要执行：
# python3 -m http.server 4174 --bind 127.0.0.1 --directory /tmp/xfer-bilingual-preview-20261208
```

暂停时无后台任务继续修改工作树，无自动部署、推送或公网发布；保留的进程仅服务预览。剩余工作包括失败验收定位、Sync 真实隔离事件链路、最终双语浏览器与截图、网页收尾提交和独立安全审查。本记录不代表功能交付或全量验收通过。
