# Xfer 首用候选整体验收

日期：2026-12-09（Asia/Taipei）。本轮从 `08acfafc0a3f02a61cfa761e4c597dedcce61877` 继续，早期功能候选为 `1546f5e`，首用设计基线为 `04cb79bc7d5ba5d84dd0f1e6832e95f0a5dd8e01`。最终提交以本报告所在的 Git commit 为准。

本次仅本地实现、构建、安装和验收。没有部署、push、上传制品、改生产配置或改动已发布归档；Sync 服务代码和独立模块均未修改。

## 交付范围

| 功能 | 当前行为 | 运行证据 |
| --- | --- | --- |
| 官网中英完整切换 | Relay/Sync 全文、导航、复制反馈、可访问标签、主题按钮标签、标题、描述和 `html.lang` 同步；刷新保持选择；两种语言共用技术命令字节 | `08acfaf` 的四组浏览器回归，56 次真实剪贴板比对和四个模拟拒绝负例，见下方截图及浏览器日志 |
| 七牛准备 | 仅安装 Xfer；向导自动下载官方 qshell v2.22.1，按固定 SHA256 验证后原子安装到用户目录，不 sudo、不修改系统 PATH | 本轮从真实 curl 安装的候选启动冷 `xfer init`，无外部 qshell；成功运行受管 qshell 的 `version` |
| 已有七牛配置 | `workflow.json` 与独立 YAML 中的七牛 storage/profile 保留；七牛替换需输入 `replace`，保留 `.backup`；旧 `.env` 不自动导入 | SSH 新增、重复与失败初始化后，旧 workflow 字节不变；旧 YAML 完整备份，旧 storage/profile 保留；七牛取消/断网失败后旧配置不变，重试成功后备份仍保留 |
| 自有中转机 | `xfer init` 新增 SSH/SFTP profile；复用 agent/私钥和可信 `known_hosts`，验证目录后保存；`put/get` 走 SFTP，不请求 shell/exec | 隔离 loopback SSH 服务、临时密钥、两套独立客户端目录；两端各走 PTY init，实际上传/下载 212,992 bytes、内容与摘要相同 |
| SSH 失败与原子性 | 错指纹/错密钥、目录越界、符号链接、不同内容同 key 拒绝；暂存目录完成后原子 rename 发布；下载校验失败不留下目标文件 | CLI 负例及 SFTP 并发回归；两个并发写入只有一个成功，另一个 CONFLICT，manifest/payload 对应一致 |
| 当前候选 curl 安装 | 用既有打包器生成固定版本 `0.1.0-local.20261208`，本机临时 HTTP 目录服务归档及 `.sha256`；安装器验证后安装 | 实际安装到带空格的临时 bin 路径，`version/help/init` 与后续所有传输均运行安装后的该二进制 |
| 发布边界 | 官网目前仍是旧预览发布范围；当前新向导和 SSH 功能属于本地候选 | 官网安装文案明确当前候选源码安装与旧 `0.1.0-preview.1` 固定 curl 路径的区别；本轮不发布 |

普通 `put/get` 的既有七牛路径使用 Go SDK；兼容 `upload/download/harbor` 使用 qshell。普通文件中转不要求 Docker/zstd，镜像归档和独立 Sync 服务仍按原有依赖运行。没有为本任务新增云厂商 CLI 安装步骤。

## 本轮定位并修复的缺陷

1. **agent 中有其他密钥时，指定私钥没有被继续尝试。** 原实现把 agent 和每个文件分别作为多个 `publickey` AuthMethod，Go SSH 每种认证方法只尝试一次；合并 signer 到同一个 `ssh.PublicKeys` 后恢复。回归覆盖仅 agent 和“无关 agent + 正确文件密钥”。`defer c.Close()` 本身没有提前关闭：它在 `Open` 返回后执行，握手已完成，agent-only 的真实握手和后续下载均通过。
2. **上传取消在某些阶段返回 INTERNAL。** 关闭 SSH 连接后，OpenFile/Write 等可能先返回网络错误；统一保留上传错误的 `ctx.Err()`，实际 SIGINT 返回 130 / INTERRUPTED，任务记录也能保持中断状态。CLI 暂存阶段取消和传输读写阶段取消均有证据。
3. **30 秒 deadline 错当成整个传输时限。** 改为每次 socket 读写续期的无进展限制；真实停滞上传在约 30 秒失败，活跃流超过短测试阈值仍可完成。没有把短阈值的 `net.Pipe` 测试说成公网长时间吞吐测试。
4. **qshell 响应体读取时取消丢失上下文原因。** 保留 `ctx.Err()`；单测在收到部分响应体后取消，旧二进制保持原字节，未缓存部分归档，重试仍执行完整校验。

## 实际执行与退出码

| 命令 / 实际入口 | 退出码与结果 |
| --- | --- |
| `python3 apps/relay/scripts/test-first-use.py --proxy http://127.0.0.1:1086` | 0；完整本地打包、HTTP curl 安装、PTY init、双端传输、失败与重试、官方 qshell 冷准备链路 |
| `go test -count=1 -race -timeout 90s -v ./apps/relay/internal/storage/sftp ./apps/relay/internal/tools` | 0；包含真实 SSH/SFTP、并发冲突、取消、30 秒停滞和受管工具校验回归，无 race 报告 |
| `make check build` | 0；格式、shell、vet、Go 单测、安装生命周期和 Relay 构建均通过；安装器校验失败日志是预期负例 |
| `make web-build` | 0；沿用 `--emptyOutDir false`；JS gzip 13.49KB、CSS gzip 2.76KB，未删除旧静态资源 |
| `node --check apps/web/src/main.js` | 0 |
| `aistd doctor --dir .` | 0；只证明固定标准快照完整性，不等于产品或云服务验收 |
| `python3 apps/web/scripts/test-locales.py <Orca page id>`（08acfaf） | 0；中英 × 1440×900 / 390×844 四组，56 次系统剪贴板比对、失败提示、两条指南、刷新和主题标签回归；本轮官网源码未变，预览再次确认可达 |

常规 `go test` 会跳过仅用于外部 CLI 验收进程的 `TestFixtureServer`。上面的 Python 脚本实际编译测试二进制并显式启动该 fixture，再用独立安装后的 CLI 进程连接它；跳过项没有被算作普通单测通过项。

完整本轮日志见 [first-use-runtime.txt](evidence/first-use-runtime.txt)，既有双语证据见 [bilingual-20261208.txt](../apps/web/evidence/bilingual-20261208.txt)。脚本只生成临时测试密钥与假七牛凭据，向导输出断言 AK/SK 未回显；真实用户密钥、云账号和原有配置未用于验收。

## 双端真实入口与摘要

测试 SSH 服务仅监听自动分配的 loopback 端口，只接受临时授权公钥和 `subsystem sftp`，拒绝 shell/exec。它使用真实 SSH 握手与 SFTP 协议，不替换 Store 接口。上传机和下载机使用独立 `XFER_HOME`、各自运行交互向导，并连接同一服务器专用目录：

```sh
# 两台设备各自交互执行，选择「自有服务器 SSH/SFTP」
/absolute/path/to/installed/xfer init

# 上传端
/absolute/path/to/installed/xfer put ./hello.bin --key tests/hello --json

# 下载端
/absolute/path/to/installed/xfer get tests/hello -o ./received.bin --json
shasum -a 256 ./received.bin
```

实际两端均退出 0，`bytes=212992`，逐字节内容一致，摘要为：

```text
sha256:5bbec268fe4813bc8ca712ca05f9c7953544cc26e9dfd20d873a29c89f334df1
```

同 key 不同内容退出 1 / CONFLICT；`../escape`、`/absolute`、`x/../../escape` 和 root/payload/objects-parent 符号链接退出 2 / INVALID_PATH；错误主机指纹、错误私钥初始化退出 1 / AUTH_FAILED；篡改 payload 的下载退出 1 / CHECKSUM_MISMATCH，没有创建目标文件。所有这些失败后，原有七牛 workflow 与 YAML 备份保持不变。

对 128MiB 上传在远端暂存阶段注入 SIGINT，约 0.039 秒后退出 130 / INTERRUPTED；暂停服务响应后约 30.036 秒退出 1 / INTERNAL（网络无进展超时）。两个失败均没有发布目标对象，恢复服务后用相同 key 重试退出 0，摘要为：

```text
sha256:254bcc3fc4f27172636df4bf32de9f107f620d559b20d760197e452b97453917
```

另有 agent-only 的已安装 CLI `init/get` 成功。服务器 trace 仅包含 `subsystem sftp`，没有 exec 或 shell 请求。对普通服务器的人工实测步骤和主机指纹准备要求已补入 [README](../README.md)。

## 本地 curl 安装证据

测试把当前 Relay 源码复制到独立临时目录，再调用既有 `apps/web/scripts/package-release.sh`。仅临时副本中的 `dist/releases/0.1.0-local.20261208` 和 `latest` 被创建，不写入原工作区已发布路径。一个实际执行的命令为：

```sh
curl -fsSL http://127.0.0.1:57113/install.sh | \
  XFER_VERSION=0.1.0-local.20261208 \
  XFER_RELEASE_BASE_URL=http://127.0.0.1:57113/releases \
  XFER_INSTALL_DIR='/private/var/folders/16/7vrstbz95431pzgb79v1wxrm0000gn/T/xfer-first-use-xxw9qrag/bin space' sh
```

这条 loopback 地址和临时安装路径属于已完成且清理的测试，不是公开安装地址。安装命令退出 0，安装器实际下载固定版本归档与校验文件，执行 SHA256 验证、二进制识别和版本匹配后原子安装。`version` 返回 `xfer 0.1.0-local.20261208 (unknown, unknown)`，`help` 退出 0；PTY `init` 菜单可用，取消退出 130；之后 SSH/七牛两种 init 均实际成功。`unknown` 是既有本地打包器未注入 Commit/BuildTime 的输出，不代表正式发布元数据。

安装器不替用户修改 shell 配置，本轮通过安装器打印的完整绝对路径运行含空格路径的二进制；没有假称父终端能自动找到新 `xfer`。用户自行加入 PATH 的方式仍由安装器和官网说明。

## 官方 qshell：失败历史与新证据

前轮不走现有代理的独立请求在 30 秒仅取得 149,297 / 8,825,784 bytes，curl 退出 28。那一条请求仍是失败记录，不能因为本轮成功而改写。

本轮只读查询系统代理设置，使用已配置的 `http://127.0.0.1:1086`，没有新增代理、认证或凭据。官方固定来源：

```text
https://github.com/qiniu/qshell/releases/download/v2.22.1/qshell-v2.22.1-darwin-amd64.tar.gz
https://api.github.com/repos/qiniu/qshell/releases/tags/v2.22.1
```

实际完整下载命令使用 `--proxy http://127.0.0.1:1086 --connect-timeout 20 --max-time 600`，curl 退出 0，HTTP 200，8,825,784 bytes，用时 6.195829 秒。新获取的官方 tag 元数据、编译时固定值与本地归档 SHA256 三者一致：

```text
b92436f86e394e990abee3a671210602af8586ef3beb457171690a1e1f9e1efa
```

只从已验证归档提取 qshell，运行 `version` 退出 0，输出 `v2.22.1`。进一步在独立用户目录、PATH 不含外部 qshell、没有受管缓存时，从刚安装的 Xfer 运行真实 PTY `xfer init`；该进程通过命令作用域 `HTTP_PROXY/HTTPS_PROXY` 使用已有代理，实际下载同一官方归档，校验后在 `XFER_HOME/tools/qshell-2.22.1-darwin-amd64/qshell` 准备成功（权限 0700），配置权限 0600，受管版本执行成功。

再验证四条路径：有已验证缓存时即使代理不可达重复 init 仍退出 0；无缓存时对测试停滞代理 Ctrl+C 退出 130；代理不可达时退出 1；取消与失败均保留旧配置、没有把部分归档缓存为成功。恢复现有代理后重跑同一 init 退出 0，并保留旧 `.backup`。工具单测另外覆盖响应体部分读取后取消和 SHA256 不匹配。

本轮实际下载/执行平台仅为本机 Darwin amd64，没有据此宣称四平台均完成运行验收。Linux/ARM 的固定哈希和支持表仍属于代码覆盖，原生运行需在对应机器补验。

## 预览与截图

保留的生产构建预览：[http://127.0.0.1:4174/](http://127.0.0.1:4174/)。使用右上角 EN / 中切换两种语言，刷新保留选择。Orca 保留终端为 `term_ae77f41d-906f-4005-9449-96eaa26703d6`，服务目录 `/tmp/xfer-bilingual-preview-20261208`。本轮再次检查英文 lang、标题、14 段命令和语言按钮目标；官网 JS/CSS 没有新增修改，下列 08acfaf 的最终截图仍对应此构建：

- [中文桌面 1440×900](../apps/web/evidence/bilingual-20261208-zh-1440px.png)
- [英文桌面 1440×900](../apps/web/evidence/bilingual-20261208-en-1440px.png)
- [中文 390×844](../apps/web/evidence/bilingual-20261208-zh-390px.png)
- [英文 390×844](../apps/web/evidence/bilingual-20261208-en-390px.png)

构建后恢复了既有 `apps/web/dist` 入口，清理本轮生成的无关未跟踪资源；独立预览快照和终端保留，旧预览/归档资源未删除。

## 限制与风险

- SSH 服务是隔离本地实现，两个客户端是独立进程/配置目录，不是两台物理机器或互联网 SSH 主机；没有宣称真实公网链路、系统 sshd、跳板机或高延迟负载验收。
- SFTP 目录必须由管理员准备并可信，客户端拒绝已存在的符号链接与越界 key；没有在敌对服务器或恶意并发替换文件系统路径的环境中验证。主机身份确认依赖用户事先核对的 known_hosts。
- 断连后连接已关闭，清理 RPC 可能失败，远端可残留权限 0700 的 `.part-*`；它们不会成为可下载对象，需管理员确认无活动上传后清理。没有增加自动远程垃圾回收或删除命令。
- 不支持远端覆盖、远端删除、SFTP task resume、ssh_config 别名/跳板；不同内容请用新 key，失败可重跑原命令。加密私钥依赖用户现有 agent。
- 七牛向导准备成功不等于 AK/SK 鉴权或 Bucket 读写验收；本轮只使用假凭据，不访问真实七牛数据。真实 Kodo、Harbor、Hub/ACR/TCR 和通知链路未重新验收。
- 当前候选未公开发布；官网旧 `0.1.0-preview.1` 的下载范围不能代表新功能已上线。发布固定版本/平台归档、校验文件和新版安装器仍需单独授权与发布流程。
- 本轮没有独立安全审查或屏幕阅读器人工验收；AISTD doctor 和静态审阅不代替这些门禁。新增的 Go race 与 CLI 运行证据仅覆盖上述列明场景。
