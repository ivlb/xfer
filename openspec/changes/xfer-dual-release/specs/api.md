# 双站发布、下载与镜像契约

## 触发矩阵

| 可信事件 | GitHub ivlb/xfer | Gitea hlb/xfer |
|---|---|---|
| PR | 只构建 | 只构建 |
| dev push | 构建 | 构建并发布 Sync、Web 的 dev-<short-sha> 到 Hub |
| main push | 构建、部署 xfer.vlb.cn，并保留现有 Sync 的 GHCR revision 镜像发布 | 构建并发布国内 Web 的 main-<sha7> 和 latest 到 Hub |
| relay-vX.Y.Z | 发布 Relay Release | 发布 Relay Release |
| sync-vX.Y.Z | 发布 Sync Release 与 GHCR 正式镜像 | 发布 Sync Release 与 Hub 正式镜像 |
| web-vX.Y.Z | 发布 Web 静态包 Release | 发布 Web 静态包 Release 与 Hub 固定版本镜像，禁止更新 latest |
| vX.Y.Z | 保留旧 Relay 标签和用途，沿用 Relay 发布规则 | 同左 |

- 标签 MUST 与对应版本文件精确匹配。旧 v 标签 MUST 仍匹配根 VERSION，与 relay-v 同版本时核验已存在的版本来源、固定资产和标签，保留旧标签及 URL。冲突 MUST 失败。标签触发的发布仅限对应模块，Web 站点切换由 main 事件处理。
- 发布 MUST 在构建和校验成功、完整提交和仓库身份匹配后执行。无效事件、来源或版本 MUST 在获取发布凭据前失败。仅允许每个动作使用目的地所需权限。
- Relay Release MUST 提供四平台 xfer-<os>-<arch>.tar.gz、同名 .sha256 及构建校验清单。归档保留 release.json。Sync Release MUST 提供已验证的 linux/amd64 镜像归档与 SHA256SUMS。Web Release MUST 提供 xfer-web.tar.gz 与 SHA256SUMS。发布记录 MUST 可查对应模块、版本、完整 commit 和制品校验值。
- 固定 OCI 仓库为 ghcr.io/ivlb/xfer-sync、hub.vlb.cn/public/vlb/xfer-sync、hub.vlb.cn/public/vlb/xfer-web。Sync 正式镜像用 X.Y.Z 标签并按既有规则推进 latest。国内 Web 的 main MUST 发布固定标签 main-<sha7>（提交 SHA 的前 7 位），校验后将 latest 指向同一 digest。web-v MUST 发布固定 X.Y.Z 标签，且 MUST NOT 创建或更新 latest。短 SHA 冲突 MUST 由完整 revision 核验阻断；同名固定标签与资产 MUST 校验已有对象，禁止覆写不同内容。可变标签只能在所属发布完成固定制品校验后推进。
- Release 失败或超时后 MUST 读回目标状态再重试。跨站部分成功 MUST 独立记录并允许单站补发。相同版本的固定制品重试 MUST 使用首次留存候选或复用已校验的现有制品。

## Web 下载与运行配置

- 公网 Web MUST 通过 xfer.vlb.cn 的 Workers Static Assets 提供服务，无 R2。新增正式下载 MUST 指向 GitHub ivlb/xfer 对应模块的固定标签资产。站点推荐 Sync 镜像 MUST 指向 GHCR 正式版本。
- 公网已有 GET /install.sh、/releases/<version>/<file> 和 /releases/latest/<file> MUST 保持可用，固定版本文件必须保留原始字节和 SHA256。普通 Web 部署 MUST 保留旧安装脚本与 latest 原始字节。若明确晋升正式安装版本，须记录变化并保留历史版本固定路径。
- 国内站点 xfer.helibin.com MUST 通过非 root Web 容器提供，容器在 8080 上响应。启动配置 MUST 能在同一镜像上指定站点 URL、仓库 URL、Release 下载基址、Relay 安装版本及对应 Release 标签，以及 Sync 正式镜像版本和仓库。国内默认下载指向 git.vlb.cn/hlb/xfer Releases，默认 Sync 镜像指向 hub.vlb.cn/public/vlb/xfer-sync。镜像更新与容器重新部署为独立动作。
- 国内 GET /install.sh MUST 返回与站点配置一致的安装脚本，保持现有调用方式和环境覆盖。解析下载地址时 MUST 区分 Relay 语义版本与 Release 标签，兼容 relay-vX.Y.Z 和已发布的 vX.Y.Z。归档与校验文件按同一具体标签解析。页面、安装器、复制命令 MUST 使用有效配置，仅公开非敏感数据。
- 正式资产及安装入口的 GET MUST 能取得预期字节。发布端探测中的 401、403、超时、校验失败和未知响应 MUST 阻断对应发布或切换。缺失资源只在平台明确确认后才可创建。历史目录本身无需返回索引，校验以清单中的文件 URL 为准。
