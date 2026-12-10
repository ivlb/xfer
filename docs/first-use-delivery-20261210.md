# Xfer 首用本地候选交付与验收（2026-12-10）

本轮基于已验收候选 `459052abff136683c5a75edd3a170ef6b173a758`，起始分支 `fix/xfer-first-use-zh`，起始工作区干净。没有启动其他 Agent，没有改动 Sync 服务，没有 push、部署、上传公网制品或使用真实云数据。

## 固定候选与保留入口

- 固定版本：`0.1.0-local.20261210.1`。
- 二进制源码完整 SHA：`51b023c55becd4dce8b7b9c4e825891c80883e27`。
- 构建时间：`2026-12-10T06:08:12Z`；四个 `release.json` 与已运行平台的 `version --json` 一致。
- 本地完整交付提交为本文与截图、日志所在提交；最终完整 SHA 由交付回执列出。源码提交之后仅补充测试和证据，没有改变候选运行代码。
- 官网预览：http://127.0.0.1:4174/ ，三步入口：http://127.0.0.1:4174/#relay 。
- 保留 HTTP 发布目录：`/tmp/xfer-bilingual-preview-20261208`。
- 保留原预览终端：`term_ae77f41d-906f-4005-9449-96eaa26703d6`，原有 Python HTTP 服务 PID 62557；复用该终端，没有新建会随 Worker 关闭的预览终端。
- 当前归档与校验目录：`/tmp/xfer-bilingual-preview-20261208/releases/0.1.0-local.20261210.1`。
- HTTP 下载后留存目录：`/tmp/xfer-candidate-20261210`；原生安装结果：`/tmp/xfer-candidate-20261210/bin space/xfer`。
- 本轮开始前的本地预览备份：`/tmp/xfer-preview-before-20261210`。Git 中原有 `apps/web/dist` 入口与旧资源已恢复，候选从上述独立 HTTP 目录继续提供。

安装命令已实际执行，渲染后的安装器默认地址与网页四个下载地址均指向这个本地候选，没有借用公网旧包：

```sh
curl -fsSL http://127.0.0.1:4174/install.sh | XFER_VERSION=0.1.0-local.20261210.1 sh
export PATH="$HOME/.local/bin:$PATH"
```

本机预览只在运行它的电脑可达；容器使用 `host.docker.internal` 访问同一个服务。本轮不将其作为其他物理机器或公网可用性证据。

## 四平台制品及逐项证据

| 平台 | 下载 | 机器类型、元数据与 HTTP SHA256 | 实际运行 / 安装证据 |
| --- | --- | --- | --- |
| Darwin amd64 | [归档](http://127.0.0.1:4174/releases/0.1.0-local.20261210.1/xfer-darwin-amd64.tar.gz) | Mach-O 64-bit executable x86_64；Go GOOS/GOARCH 与 release.json 一致 | Intel Mac 原生 HTTP curl 安装、version、doctor、help、init/test/put/get 均已执行 |
| Darwin arm64 | [归档](http://127.0.0.1:4174/releases/0.1.0-local.20261210.1/xfer-darwin-arm64.tar.gz) | Mach-O 64-bit executable arm64；交叉构建、Go 架构、release.json、下载校验通过 | 在 Intel Mac 用 uname shim 选择该包，实际通过下载校验后遭 CPU 拒绝，安装器退出 1，旧二进制逐字节保留；原生 ARM Mac 未验 |
| Linux amd64 | [归档](http://127.0.0.1:4174/releases/0.1.0-local.20261210.1/xfer-linux-amd64.tar.gz) | ELF 64-bit x86-64；交叉构建与所有元数据、下载校验通过 | 现有 x86_64 Linux VM 的 amd64 容器中 HTTP 自动安装、version、doctor 退出 0，未配置 test 退出 2；未使用架构仿真 |
| Linux arm64 | [归档](http://127.0.0.1:4174/releases/0.1.0-local.20261210.1/xfer-linux-arm64.tar.gz) | ELF 64-bit ARM aarch64；交叉构建与所有元数据、下载校验通过 | 同一 x86_64 VM 中使用已有 binfmt 仿真，ARM 二进制 version 退出 0；uname shim 选择 ARM 包后 HTTP 安装与 doctor 退出 0，未配置 test 退出 2；未在 ARM 硬件运行 |

每个归档还有同名 `.sha256` 直链；实际下载并计算的 SHA256：

```text
00487a8467a3a93cc21628193eb56bbff85199195dfdb691598cb01d88f72bf7  xfer-darwin-amd64.tar.gz
eec3123a23d3e09534226d6341a6d22a58f8c81f7fae26b02db3ecfad960e89f  xfer-darwin-arm64.tar.gz
64e4777fef89134a5e38fd27665424bf59a045d065078a8719ffc9816e49a277  xfer-linux-amd64.tar.gz
593aa67429b058afe63e6e98fbc376f2171ed0579f637e2e61afa04d53df359a  xfer-linux-arm64.tar.gz
```

Linux 使用已有 `golang:1.27.3-bookworm`，本地镜像 ID `sha256:ff83b502cc6317906d9588103ac5dfcf1bed82cd2ecd386f144647f4cf91c5ef`，命令均带 `--pull never`。没有下载新镜像或模拟器。Mac 归档保留的 provenance 扩展头在 GNU tar 下出现可忽略警告，安装和校验成功；AppleDouble 额外文件已在打包器禁用。

## 用户路径与检测边界

官网中英共用三步：下载 → 配置中转 → 收发文件。第一步提供四个直链和自动选包安装，第二步区分七牛与自有 SSH 服务器，第三步显示各自的上传、接收命令。普通用户只安装 xfer；七牛向导自动准备官方 qshell。源码构建、旧预览包审计和长手工校验不再占据首次使用路径，维护边界放入开发文档。

`xfer test` 复用当前 YAML profile/storage；没有远端 YAML 选择时沿用向导的七牛 workflow.json。两种七牛配置路径均有回归；两套配置并存时应核对输出的 SSH/Qiniu 类型，并用 `--profile` 选择所需 YAML profile。

- SSH：建立实际 SSH 握手、核对 known_hosts/密钥，打开 SFTP 并检查已存在的根目录。只执行读目录元数据相关 RPC；不证明文件读写权限。
- 七牛：通过既有 SDK 带签名执行当前前缀最多一项的列表，包含上下文可取消的区域发现。不下载对象内容、不创建/删除对象、不证明上传或对象下载权限，不回显对象名或凭据。
- 未配置 / 配置无效：退出 2，并在文本模式提示 xfer init；连接、鉴权或超时：退出 1；Ctrl+C：退出 130。保留 schemaVersion 1 与既有错误码，doctor 原有契约不变。
- 检测上限 15 秒。真实 SSH 停滞返回 1 / INTERNAL，用时 15.024 秒；SIGINT 返回 130 / INTERRUPTED，用时 0.159 秒。七牛 HTTP 替身以短父 deadline 分别覆盖列表与区域发现的取消/超时。

## 实际命令、退出码与日志

日志目录：[docs/evidence/first-use-20261210](evidence/first-use-20261210/)。下列为最终候选的运行结果；安装器内部的预期负例单独断言，不能将它们理解为成功连接。

| 命令 | 实际退出码 | 证据 |
| --- | --- | --- |
| `make check build` | 0 | [最终完整日志](evidence/first-use-20261210/xfer-check-final-20261210.log)：格式、shell、vet、全部根 Go 模块测试、安装器生命周期及 Relay build |
| `XFER_RELEASE_BASE_URL=http://127.0.0.1:4174/releases XFER_VERSION=0.1.0-local.20261210.1 make web-build` | 0 | [web build](evidence/first-use-20261210/xfer-web-build-20261210.log)；Vite 构建及 render-install 完成 |
| `aistd doctor --dir .` | 0 | [doctor](evidence/first-use-20261210/xfer-doctor-20261210.log)；仅证明固定标准快照完整性 |
| `go test -race -count=1 -timeout 90s -v ./apps/relay/internal/cli ./apps/relay/internal/storage/kodo ./apps/relay/internal/storage/sftp ./apps/relay/internal/tools` | 0 | [race](evidence/first-use-20261210/xfer-race-20261210.log) |
| `go test -race -count=1 -v -run TestConnection -timeout 35s ./apps/relay/internal/cli` | 0 | [连接回归](evidence/first-use-20261210/xfer-connection-final-20261210.log)：七牛真实 HTTP 替身、401/403、网络、取消、超时、YAML 与 workflow 配置、凭据缺失 |
| `VERSION=0.1.0-local.20261210.1 PLATFORMS='linux/amd64 linux/arm64 darwin/amd64 darwin/arm64' XFER_RELEASE_DIR=/tmp/xfer-bilingual-preview-20261208/releases sh apps/web/scripts/package-release.sh` | 0 | [四平台打包](evidence/first-use-20261210/xfer-package-20261210.log) |
| `python3 apps/web/scripts/test-release.py --base http://127.0.0.1:4174 --version 0.1.0-local.20261210.1 --commit 51b023c55becd4dce8b7b9c4e825891c80883e27 --directory /tmp/xfer-candidate-20261210` | 0 | [下载及原生安装](evidence/first-use-20261210/xfer-release-20261210.log)：四套 HTTP 下载、哈希、file、Go build info、release.json、安装与 doctor |
| `python3 apps/relay/scripts/test-first-use.py --installed-binary '/tmp/xfer-candidate-20261210/bin space/xfer' --qshell-cache /tmp/xfer-qshell-proxy-full.tar.gz` | 0 | [安装后首用](evidence/first-use-20261210/xfer-first-use-20261210.log)：独立 sender/receiver、PTY 向导、SSH 实际连接与传输、取消/失败/重试、官方缓存 |
| Linux 原生/ARM 仿真 HTTP 安装命令 | 0 | [完整 docker 命令及输出](evidence/first-use-20261210/xfer-linux-20261210.log)，[可重复脚本](evidence/first-use-20261210/linux-check.py) |
| Darwin ARM 选择与拒绝执行负例 | 测试脚本 0；安装器预期 1 | [输出](evidence/first-use-20261210/xfer-darwin-arm-20261210.log)，[脚本](evidence/first-use-20261210/darwin-arm-check.py) |
| `VERSION=0.1.0-local.20261210.1 PLATFORMS=freebsd/amd64 ... sh apps/web/scripts/package-release.sh` | 预期 2 | [不支持平台](evidence/first-use-20261210/xfer-unsupported-20261210.log) |
| `python3 apps/web/scripts/test-locales.py 7701d729-fb35-41ee-bc38-d1d75c380cf2` | 0 | [Orca 浏览器完整回归](evidence/first-use-20261210/xfer-browser-20261210.log)：64 次系统剪贴板逐字比对、16 次实际下载点击、四组语言/尺寸、刷新、两条指南、复制拒绝、主题标签、键盘与 console |
| 三步键盘激活与定位截图 | 0 | [位置检查](evidence/first-use-20261210/xfer-steps-20261210.log)，[脚本](evidence/first-use-20261210/capture-steps.py)：12 个目标均在 24px scroll padding 位置，页面无横向溢出 |

安装器生命周期另有缺失 checksum、错误 SHA256、版本不匹配、外来可执行文件/符号链接、FreeBSD 与 riscv64 拒绝，以及旧安装保留的回归。首次制品结构检查曾因 macOS AppleDouble 文件退出 1；禁用后重新固定候选并重跑，当前归档结构检查退出 0。

## SSH 真实入口与摘要

服务是隔离 loopback SSH/SFTP 测试服务，只接受临时公钥和 `subsystem sftp`，不是替换 Store 接口；拒绝 exec/shell。发送与接收使用分别初始化的 XFER_HOME、两个独立 CLI 进程，实际运行 HTTP 安装的当前二进制。

`init/test/put/get` 均退出 0。上传下载 212,992 bytes，逐字节一致，两端摘要：

```text
sha256:5bbec268fe4813bc8ca712ca05f9c7953544cc26e9dfd20d873a29c89f334df1
```

错误密钥/指纹退出 1 / AUTH_FAILED；连接不可达退出 1 / INTERNAL。越界与符号链接拒绝、不同内容同 key 冲突、篡改下载拒绝且不留下目标文件、取消及同 key 重试均有实际运行证据。原有七牛 workflow 和 YAML 备份在失败路径保留。

128MiB 上传 SIGINT 退出 130 / INTERRUPTED，约 0.042 秒；网络无进展超时退出 1 / INTERNAL，约 30.174 秒。恢复服务后同 key 重试成功，摘要 `sha256:254bcc3fc4f27172636df4bf32de9f107f620d559b20d760197e452b97453917`。这些是传输的无进展时限，与 xfer test 的 15 秒检测时限分开验证。

## qshell 与七牛边界

复用现有完整官方 Darwin amd64 v2.22.1 归档 `/tmp/xfer-qshell-proxy-full.tar.gz`，本轮重新计算 SHA256 为 `b92436f86e394e990abee3a671210602af8586ef3beb457171690a1e1f9e1efa`，与固定代码值一致。在全新隔离配置目录中，只预置该缓存、无外部 qshell、代理不可达，实际 PTY `xfer init` 校验、解包和安装成功，受管 qshell `version` 输出 v2.22.1、退出 0。

七牛连接测试使用可审计本地 HTTP 服务，断言鉴权头格式、bucket/prefix、limit=1 及请求方法/路径，断言没有额外写入请求并检测敏感输出；真实七牛账号、Bucket 权限和云端读写没有验收。本轮没有重做官方长下载，也没有使用真实云数据。

## 截图与视觉验收

保留原绿色终端视觉、语义色、字体、明暗主题、响应式代码区域和复制反馈；本轮使用 ponytail、modern-web-guidance、frontend-skill、Orca CLI 及项目 AISTD。检索 responsive-design 后沿用现有布局，没有新增依赖或平台特性。

- [中文桌面](../apps/web/evidence/first-use-20261210-zh-CN-1440px.png) / [英文桌面](../apps/web/evidence/first-use-20261210-en-1440px.png)
- [中文 390px](../apps/web/evidence/first-use-20261210-zh-CN-390px.png) / [英文 390px](../apps/web/evidence/first-use-20261210-en-390px.png)
- 同目录每组另有 `-install`、`-configure`、`-transfer` 分步截图。鼠标点击与 URL 目标由完整浏览器回归验证；分步截图另外用真实键盘 Enter 激活并核对坐标，避免自动化中离屏点击滚动时机影响截图。

## 未验证项、风险与回退

1. Darwin arm64 未在原生 Mac 上执行；Linux arm64 为现有仿真，不能宣称原生 ARM 硬件通过。没有验证 ARM 上的完整双端 SSH 传输。
2. SSH 是隔离本机协议服务与两个进程，不是两台物理机器或公网 sshd/跳板机链路；没有验证敌对服务器、恶意并发路径替换或广域网吞吐。
3. 七牛仅 HTTP 替身与官方工具缓存；真实账号、上传/下载权限未验。xfer test 成功不等于端到端传输成功，也不验证 qshell 各种兼容工作流。
4. SFTP 沿用无远端覆盖/删除/resume 的边界；断连可残留权限 0700 的 `.part-*`，不作为已发布对象，应由管理员确认无活动传输后清理。
5. 没有执行公网发布、真实云验收、Sync 服务 E2E、独立安全审查或人工屏幕阅读器验收。AISTD doctor 仅核验快照完整性。
6. 回退本机预览可用 `/tmp/xfer-preview-before-20261210` 恢复旧入口/安装器/资源；本地 CLI 可用既有安装器选择仍保留的固定旧版本。公网和已有真实用户配置未改动。
