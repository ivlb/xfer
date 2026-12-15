# Xfer 双站发布

## 背景与目标

Xfer 已在 GitHub 和 Gitea 构建 Relay、Sync、Web，并按部分分支和标签发布镜像。公网 Web 仍依赖手动准备历史下载再部署，国内 Web 镜像仍在构建时写入公网安装来源。双站发布将站点、下载和镜像分别接到对应的发布平台，保留公网已分发的安装入口与历史文件。

| | 公网 | 国内 |
|---|---|---|
| Web | xfer.vlb.cn，Cloudflare Workers Static Assets | xfer.helibin.com，非 root Web 容器 |
| 正式下载 | GitHub Releases，ivlb/xfer | Gitea Releases，git.vlb.cn/hlb/xfer |
| 镜像 | ghcr.io/ivlb/xfer-sync | hub.vlb.cn/public/vlb/xfer-sync、xfer-web |

复用当前按提交构建、按模块校验制品的流水线。dev 继续构建并发布国内开发镜像。main 部署公网 Web，并发布国内正式 Web 镜像。relay-v、sync-v、web-v 各自发布对应模块，保留旧 v 标签的 Relay 语义。

## 范围

覆盖流水线触发与发布身份、制品格式和版本、网站下载与安装来源、旧包保护和回滚。下载沿用现有 HTTP 和 OCI 协议，业务 API 与数据库模型沿用现状。方案采用 Workers 静态目录、双侧 Releases 和镜像仓库，无 R2。国内生产容器的切换由站点部署方执行。

## 验收要点

- 旧公网安装器、固定下载和兼容别名逐项复核，缺档、字节冲突或基线不明时阻断公网部署。
- 国内镜像以非 root 运行，同一镜像通过启动配置切换下载、安装器和镜像引用，国内默认链接全链路可用。
- 分支及标签仅触发对应发布动作。两侧按完整 commit 和各自制品哈希校验，部分失败可按目标幂等补齐。
