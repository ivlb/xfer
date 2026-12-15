# 双站发布设计

## 边界与契约来源

本变更的 specs/api.md 定义发布与下载契约。构建复用 .github/workflows/build.yml、.gitea/workflows/build.yml、scripts/ci-build.sh 和现有镜像校验。版本由根 VERSION、apps/sync/VERSION、apps/web/package.json 分别管理。构建任务输出候选，发布任务消费同次运行的已校验制品。业务服务无需参与发布。

docs/development.md 规定公网部署前保存旧安装器、下载和 Worker 版本。现有 apps/web/src/main.js 的仓库地址、Sync 镜像和构建期下载来源，以及 apps/web/scripts/render-install.sh 的安装源，实施时统一迁移到站点配置。scripts/ci-image.sh 的国内目的地已使用 public/vlb，旧说明和人工入口中的 public/xfer-sync 需要明确兼容边界，避免自动发布走错仓库。

## 公网 Web 与历史制品

main 构建输出干净的站点目录。首次上线时，以当前活动 Worker 版本和可信历史清单建立基线，逐项收录旧 /install.sh、固定版本文件及 /releases/latest 下的兼容文件，包含旧 Sync 下载和可验证的散列。仅探测当前版本、猜测旧版本或试探目录 URL 都不足以建立完整清单。无法从历史发布记录、构建制品或已有存档证明清单覆盖时，停止切换并补齐。

已发布的归档、校验文件与旧安装入口按 URL 和 SHA256 保留。可从可信存档或固定版本 Release 取回对应字节。后续构建从清单恢复旧文件，再加入新页面与静态资源，核验无覆盖和目录越界后做 Wrangler dry-run。普通 main 更新沿用旧安装器与 latest 字节。新版本激活由后续明确选择已验证的正式制品并走同样的 main 部署门禁，固定路径始终保留。新增下载优先用固定版本 Releases URL，避免把新增大包复制进 Workers 静态目录。若旧包超出部署可接受范围，停止部署并保留当前 Worker。

按站点串行部署。记录旧 deployment 与 version ID，切换前复核活动版本仍与基线一致。上线后验证 HTTPS、安装器及各旧文件的 GET 状态和 SHA256。失败时恢复先前 Worker version，再按旧清单核验。旧版本号与静态清单均写入发布记录。

## 国内 Web 与站点配置

保留 linux/amd64、非 root 用户和 8080 运行入口。镜像包含静态页面和安装器模板，启动时验证公开 URL 与固定版本信息，在容器可写目录生成站点配置和 /install.sh，失败即退出。应用与安装脚本使用同一来源配置，安装器可继续接受现有 XFER_RELEASE_BASE_URL 和 XFER_VERSION 覆盖。只读镜像层与普通用户在容器生命周期内保持有效。入口、下载、文档链接与复制命令使用同一站点的配置。

国内运维采用镜像 digest 和启动配置切换。部署方保留前一 digest 及其配置，出现启动、链接或安装回归时恢复这一组合。main 发布 main-<sha7> 正式镜像，校验后将 latest 指向相同 digest。web-v 发布固定版本镜像和 Web 静态包，禁止推进 latest。两者的发布与容器上线可以独立核验。

## 失败与重试

分平台构建保留当前 runner 依赖和制品流程，减少跨站发布权限与网络耦合。构建时间已进入现有 Relay 包元数据，因此两站各自验证字节与 SHA256，共同验证版本、完整 commit 和平台，跨站字节一致性不作为验收条件。

Releases 与 Registry 独立完成，无跨服务事务。优先暂存 Release 资产，逐项校验同名资产，发布后读回固定资产与 digest，再更新允许的可变标签。按目标与模块串行发布，网络限时并仅对可重试错误有限重试。权限错误、超时后无法判明写入状态、既有同名制品冲突均停止并读回核对。部分完成时保留已核验的固定制品，记录缺失目标并从原制品补齐。可变标签若已提前移动，恢复先前已记录的 digest。

发布权限限定可信仓库和动作。PR 只取得构建权限，发布任务单独取得目标凭据，日志仅保留各站目标、完整 SHA、模块版本、校验值、digest 与执行结果。正式 Release 及镜像的匿名读取能力须由实施验证，访问策略沿用现有配置。
