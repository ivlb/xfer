# Xfer 开发指南

## 仓库结构

```text
apps/relay/
  main.go              CLI 入口
  internal/            CLI、传输、Provider、任务状态、嵌入的 Shell 工作流及测试
apps/sync/             独立 registry-sync Go module、Dockerfile、契约、部署与测试
apps/web/              Xfer 官网、安装器和 CLI 发布包脚本
docs/                  使用、开发与验收文档
openspec/              变更提案与任务记录
Makefile               仓库级开发入口
install.sh             从源码安装 xfer
go.mod / go.sum        Go 模块及依赖锁定
dist/                  本地构建产物，不纳入 Git
```

应用各自放在 `apps/<name>/`，测试跟随实现。Relay 使用根 Go 模块；Sync 保留自己的 `apps/sync/go.mod`（模块名 registry-sync），根 `go test ./...` 不包含 Sync，必须另跑 `make sync-check sync-test-race sync-build`。三者独立版本与发布入口，互不导入应用源码。历史技术设计和 OpenSpec 按形成时的目录记录，当前构建路径以本页和 Makefile 为准。Sync 的容器、契约、通知与发布说明见 [Sync 开发入口](../apps/sync/README.md)。

## 开发命令

| 命令 | 用途 |
| --- | --- |
| `make help` | 查看常用目标 |
| `make build` | 构建 `dist/xfer` |
| `make check` | Go 格式、Bash 语法、`go vet`、Go 测试 |
| `make test` | 不使用测试结果缓存，重跑测试 |
| `make fmt` | 格式化 Go 源文件 |
| `make install` | 从源码安装到 `~/.local/bin`；可通过环境变量 `XFER_INSTALL_DIR` 指定路径 |
| `make uninstall` | 仅删除对应安装目录中的 Xfer 二进制，保留配置和数据 |
| `make installer-check` | 在隔离目录测试安装、升级、回退、卸载和异常保护 |
| `make clean` | 只删除 `dist/xfer`，保留配置和数据 |

官网部署使用 Workers Static Assets：`make web-deploy` 会构建官网并运行 `wrangler deploy`。正式发布前设置 `XFER_RELEASE_BASE_URL=https://xfer.vlb.cn/releases`；部署需要本机 Wrangler OAuth 登录并具备 Workers 写权限。

安装包需先在仓库根执行 `make web-release VERSION=0.1.0-preview.1`。默认只打包当前平台；设置 `PLATFORMS="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"` 可一次生成四套，`XFER_RELEASE_DIR` 可将输出隔离到指定本地目录。归档同时包含 version、完整源码 commit、buildTime、OS 与架构元数据 `release.json`；二进制 `version --json` 返回相同元数据。产物及 SHA-256 放在 `dist/releases/<version>/` 与 `dist/releases/latest/`。`make web-build` 会把这些文件复制进 `apps/web/dist/releases/`。在 `make web-preview` 下可用本地安装命令验收。正式发布或后续更新官网前，须备齐并保留此前已发布的制品目录：Workers 静态部署以本次构建产物为准，不会保留缺失的包。

不使用 Make 时：从仓库根运行 `go build -o ./dist/xfer ./apps/relay`（先创建 `dist/`）、`go test ./...` 或 `bash install.sh`。

官网安装脚本由 `make web-build` 生成到 `apps/web/dist/install.sh`。本地默认使用 `http://localhost:4173/releases`；正式构建显式设置：

```bash
XFER_RELEASE_BASE_URL=https://xfer.vlb.cn/releases XFER_VERSION=<already-published-version> make web-build
```

发布目录需要提供以下制品：`<version>/xfer-<os>-<arch>.tar.gz` 和同名 `.sha256`。归档内必须包含可执行文件 `xfer`。

当前单行入口按站点 origin 生成 `curl -fsSL <origin>/install.sh | sh`，版本由发布时 `XFER_VERSION` 固定进渲染安装器，默认候选为 `0.1.0-local.20261210.3`。不能把未打包的版本写进安装器；四平台 HTTP 下载与 SHA256 验证后才可提供候选。缺 PATH 时仅处理默认 Bash/Zsh 的普通启动文件；当前进程不可能更新父终端环境。未知 Shell、ZDOTDIR、自定义安装目录和链接配置文件仅提示手动操作。

SSH 默认 profile 下 `upload <file>` / `download <filename>` 使用原生传输和摘要校验；旧 put/get 仍支持指定 key、目标路径及旧对象。文件名上传同时在服务器配置目录原子发布原始文件，通过 SFTP hardlink 保持与私有 payload 一份内容。硬链接扩展不可用时不降级成可能覆盖目标的 Rename；返回失败并保留完整对象可供旧 get 恢复。目录与带路径 key 仍按旧布局处理，禁止将私有 objects 元数据作为可清理缓存。

`.3` 修复旧对象恢复发布：重试 `put --key` 复用 `Get` 的路径与普通文件校验，读取 payload 并核对当前输入及旧 manifest 的大小和 SHA256，再执行原有不覆盖 hardlink。异常保留数据供管理员处理，不报告成功；完整对象仍可恢复，并发恢复只允许一次原子发布。`.2` 固定包仅保留历史证据，不应退回它执行恢复发布；详见[修复与复验报告](sftp-recovery-fix-20261210.md)。

## 怎么验收

1. 本地执行 `make check` 和 `make build`，确认都退出 `0`。用构建产物运行 `version`、`help`、`upload --help`、`download --help` 和 `harbor --help`。兼容工作流测试使用临时 `workflow.json` 与替身命令；Go Provider 使用独立的 `XFER_HOME/config.yaml`，不需要真实凭证。
2. 在隔离的 `XFER_HOME` 下运行 `xfer init`，用方向键选择七牛，录入授权测试凭证、Bucket 和隔离前缀。机器 A 用 `xfer upload <文件>` 和 `xfer upload <目录>` 上传样本，机器 B 用 `xfer download prefix <测试对象前缀> <输出目录>` 下载；对照实际 key、文件 SHA-256 和目录内容。
3. 在授权测试环境用 `xfer upload <测试镜像>`、`xfer download <测试镜像>` 和 `xfer harbor <测试镜像>` 走完整镜像链路。验收通过要求可读取旧格式镜像包及校验文件，归档可导入，且目标 Harbor 项目可看到预期镜像标签。不要使用生产凭证或共享前缀。

[七牛 SDK 适配器验收指南](xfer-kodo-test.md)适用于独立的 `put/get` 路径，不替代上面的三个工作流验收。当前 Windows 原生验收暂缓，真实七牛和 Harbor 验收尚未完成。

## 首用候选维护记录（2026-12-10）

用户入口现为下载 → 配置中转 → 收发文件，只安装 xfer，七牛向导自动准备 qshell。新增只读 `xfer test`，不运行 doctor 的写目录探针，不创建远端对象；七牛限量列表不等于下载/上传权限，SSH 的目录检查不等于文件读写权限。检查优先 YAML 当前 profile，未选择远端 YAML 时使用兼容 workflow.json；两套配置并存时请核对输出的 SSH/Qiniu 类型，显式用 `--profile` 选择需要检测的 YAML profile。`doctor` 原契约不变。

`xfer test` 使用 15 秒上下文，网络/鉴权/超时返回 1，缺失或无效配置返回 2，SIGINT 返回 130；JSON schemaVersion 1 与既有错误码保持不变。区域发现改为已安装七牛 SDK 的上下文接口，避免旧 BucketManager 在 discovery 使用后台上下文。不会输出返回对象名、服务端原始错误或凭据。

固定候选从完整源码 commit 构建；报告可单独追加提交，不改变二进制的源码身份。对新版本使用新目录，不覆盖公网归档。回退本地预览可恢复本轮保留的旧预览目录；已安装 CLI 可用既有安装器指定先前仍保留的固定版本。不 push、部署或访问真实云数据。

公开旧版本 `0.1.0-preview.1` 的历史验收仅覆盖 Darwin amd64，不能证明当前向导或四平台已上线。源码安装仍可在仓库根运行 `make install`（Go 1.24+、make/Bash），首次使用页面不再要求源码构建。普通文件不需要 Docker/zstd，只有镜像工作流需要它们。Kodo 兼容前缀下载不自动校验内容，SSH put/get 自动校验摘要；需要完整手工 SHA256 示例可查历史首用验收报告。

视觉规格：保留 Xfer 绿色终端语义色、现有字体/间距/明暗主题，三步各占一个有编号的区段；平台下载为可换行文本链接，复制区保持横向独立滚动与可见键盘焦点。1440×900 与 390×844、中英、复制成功/拒绝、语言刷新保持分别验收，不新增品牌或动效系统。当前本地候选标记由页面直接展示，发布 URL 经 `XFER_RELEASE_BASE_URL` 同时注入 Vite 与 render-install，版本由 `XFER_VERSION` 注入；上线时只允许引用已实际发布的版本。
