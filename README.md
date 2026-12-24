# Xfer

`xfer` 通过七牛 Kodo 中转文件、目录和 Docker 镜像，也可将镜像推送到 Harbor。

## 第一步：安装

Relay `1.0.0` 提供 macOS Intel / Apple Silicon、Linux amd64 / arm64 四个平台的归档。打开[官网入门页](https://xfer.vlb.cn/#install)选择平台下载，或在两台设备各自运行自动选包安装：

```bash
curl -fsSL https://xfer.vlb.cn/install.sh | sh
xfer version
```

安装器固定本次可下载版本、自动选平台并校验 SHA256，默认安装到 `~/.local/bin`，无需 Go 或 sudo。下载进度与校验、安装或更新阶段写到 stderr；有总量时显示百分比，否则显示已收字节。已有 PATH 时直接运行；缺少时仅为默认 Bash/Zsh 保存配置，打开新的交互 Shell 后生效，当前终端使用安装器打印的完整路径。未知 Shell、自定义目录、ZDOTDIR 和符号链接配置文件由用户自行配置，安装器不擅自修改。子 Shell 不能改变父终端 PATH。

七牛上传现在保留有效分片断点和成功文件收据，失败或取消后以相同输入和目标重试可恢复；进度仅报告已确认字节，详情见[上传恢复说明](docs/relay-qiniu-upload-recovery.md)。

开发者源码安装、公开旧包和发布验证边界见[开发指南](docs/development.md)。

## 第二步：配置七牛或自有中转机

选择七牛时，先准备有读写权限的 Bucket 与 AK/SK；向导会自动准备所需工具。选择 SSH 时，准备下述专用服务器目录。普通文件传输不需要 Docker 或 zstd。

```bash
xfer init
```

1. 用 **↑ / ↓** 选中「七牛 Kodo」或「自有服务器 SSH/SFTP」，按 **回车**。不用输入编号。
2. 按提示粘贴 **AK** 和 **SK**，分别按回车。输入不显示是正常的。
3. 填 **Bucket**（七牛控制台显示的空间名称，不是下载网址）。**对象前缀**相当于空间里的一个目录；第一次可以直接回车使用 `xfer`。
4. 暂时不用 Harbor，在「Harbor 地址」处直接回车。首次下载官方 qshell 时会在 stderr 显示真实进度；看到「已保存七牛配置」即完成。需要取消时按 **Ctrl+C**。中途取消、下载超时或校验失败都不会替换旧配置。

选择 SSH/SFTP 时填写服务器 `host:port`、用户、已存在的远端绝对目录、可选私钥路径和 `known_hosts`。Xfer 只使用 SSH agent/密钥认证和 SFTP 子系统，先验证主机身份与目录，再追加 profile；不执行远程命令、不覆盖已有 profile、不保存密码。对象写入配置目录下的受限子目录并以摘要校验后原子发布。

先由服务器管理员准备专用目录（例如 `/srv/xfer-relay`）、SFTP 子系统和授权公钥，并通过可信渠道核对 SSH 主机指纹，写入两端各自的 `known_hosts`。不能把未核对的 `ssh-keyscan` 输出直接视为可信。向导填写实际 `host:port`，不读取 `~/.ssh/config` 的别名或跳板配置；加密私钥先由用户通过 `ssh-add` 加入现有 agent。

中转机和下载机各运行一次 `xfer init`，选择 SSH/SFTP、填同一服务器和目录。新增 profile 成为默认中转，原有七牛配置与其他 profile 保留。两端在各自不同的本地目录操作：

```sh
# 中转机：在本机创建并上传文件，记下打印的 SHA256
printf 'hello xfer\n' > hello.txt
xfer upload hello.txt --json

# 下载机：完成自己的 xfer init 后执行
xfer download hello.txt --json
shasum -a 256 hello.txt
cat hello.txt
```

成功标志是两端 `digest` 与本地 SHA256 一致、内容为 `hello xfer`。接收默认写入当前目录；上传和下载都拒绝已有同名文件。服务器配置目录中的 `hello.txt` 是原始文件，可直接 `cat`，不是自定义对象封装；它与 `objects/` 中受限 payload 为同一文件的硬链接，权限 0600。保留元数据供摘要校验和旧客户端读取，不要独立修改或删除；修改原始文件将导致下载校验失败。

旧 `xfer put <path> --key <key>` 与 `xfer get <key> -o <path>` 参数及旧对象继续可读；带路径的旧 key 保留旧存储布局。新文件名不能是隐藏名称或保留名称 objects。服务器须支持 SFTP hardlink 扩展且目录位于同一文件系统；数据先写入私有暂存目录、校验后发布对象，再以不覆盖硬链接原子发布服务器文件。硬链接不支持、目标冲突或断连时不修改既有文件；可能保留完整旧布局对象，管理员确认后可读取恢复，或用旧 put 命令在恢复硬链接能力后重试。不要自动回滚删除服务器数据。

恢复发布会重新检查保留 payload 的路径、普通文件类型、实际大小和 SHA256；异常时返回失败，保留对象且不发布服务器文件。管理员从可信副本修复后可重试 `put --key`；`upload` 仍拒绝已存在的同名对象。Relay 0.2.2 包含下载类型识别和恢复发布完整性检查。

SFTP 不提供远端覆盖、删除或 task resume；握手/传输最多容忍 30 秒无进展，SIGINT 退出 130。发布前的暂存目录不作为对象可见；断连残留的 0700 `.part-*` 仅由管理员在确认无活动上传后清理。

配置按当前用户保存，换目录也能用，不需要项目 `.env`。AK/SK 存在权限为 `0600` 的本地明文 `workflow.json` 中，请勿分享。默认位置是 macOS 的 `~/Library/Application Support/xfer/` 或 Linux 的 `~/.config/xfer/`（支持 `XDG_CONFIG_HOME`），也可用绝对路径 `XFER_HOME` 隔离。旧版使用 `.env` 的用户升级后需重新初始化一次；旧文件不会被自动导入或删除。`put/get` 使用独立的 `config.yaml`。

配置后可选运行 `xfer test`：SSH 会验证主机身份、密钥和目录；七牛会执行带签名的前缀列表（最多一项）。它只读，不上传、删除或下载对象，不证明传输读写权限。没有配置时提示 `xfer init`，网络或鉴权失败退出 1，配置错误退出 2，Ctrl+C 退出 130；检查在 15 秒内结束。可用 `--json` 保持 schemaVersion 1 输出，或用 `--profile` / `--storage` 选择 YAML 中的中转。默认先用 YAML 当前 profile；没有远端 YAML 配置时沿用七牛向导的 workflow.json。

## 第三步：传一个小文件

以下命令会在你配置的 Bucket 中创建一个带时间戳的测试前缀，不会删除远端对象。可以先在同一台机器上跑一遍：

```bash
demo_dir=$(mktemp -d) && cd "$demo_dir" &&
  prefix="xfer-demo/$(basename "$demo_dir")" &&
  printf '测试前缀：%s\n' "$prefix" &&
  printf 'hello xfer\n' > hello.txt &&
  xfer upload ./hello.txt "$prefix" &&
  xfer download prefix "$prefix/" ./received &&
  find ./received -name hello.txt -type f -exec cat {} \;
```

最后看到 `hello xfer` 就表示传输成功。换到另一台机器时，先用 `xfer init` 配好同一个 Bucket，再用实际的对象前缀执行下载。测试文件不再需要时，可在七牛控制台只清理本次测试的对象。

## 升级、回退与卸载

| 想做什么 | 从源码安装 | 官网安装器 |
| --- | --- | --- |
| 升级 | 更新仓库后再运行 `make install` | 重跑原安装命令，安装脚本固定且已提供的版本 |
| 回退 | 从所需版本的源码运行 `make install` | 用 `XFER_VERSION` 指定仍可下载的版本 |
| 卸载 | 在仓库根目录运行 `make uninstall` | 使用 `--uninstall` 参数 |

**回退示例**：指定官网上仍有安装包的版本，不需要先卸载。

```bash
curl -fsSL https://xfer.vlb.cn/install.sh | XFER_VERSION=0.1.0-preview.1 sh
```

**卸载**：可在仓库根目录运行 `make uninstall`，或使用官网脚本：

```bash
curl -fsSL https://xfer.vlb.cn/install.sh | sh -s -- --uninstall
```

自定义过 `XFER_INSTALL_DIR` 时，升级和卸载都要传入原来的目录。卸载只移除二进制，保留配置、密钥和数据。新版安装器在校验或构建失败时保留旧版，不会覆盖同名的其他程序、链接或目录。

## 常见报错

| 看到什么 | 怎么做 |
| --- | --- |
| `xfer: command not found` | 按安装器提示打开新交互 Shell，或用打印的完整路径；未知 Shell 请手动配置 PATH。 |
| `release not found` 或 `404` | 该版本或平台的安装包未发布。先检查 `uname -sm`，不要重复执行同一命令；可以改走源码安装。 |
| `xfer init` 还要求选择 `.env` 目录 | 运行的是旧版。先安装仓库里的新版本，再运行 `xfer init`。 |
| qshell 官方下载超时或校验失败 | 检查网络后重跑 `xfer init`；归档会保留在用户数据目录，校验通过前不会替换可用文件。普通 `xfer put/get` 不依赖 qshell。 |
| SSH 主机身份或目录验证失败 | 核对 `known_hosts` 指纹、密钥授权和远端专用目录；Xfer 不会绕过主机校验或回退到远程 shell。 |

## 上传到中转

`xfer upload` 自动识别本地文件、目录、HTTP(S) 文件 URL 和 Docker 镜像。文件默认保存在配置的 `$QINIU_PREFIX/files/` 下，镜像使用 `$QINIU_PREFIX/images/` 下的原有归档格式。

```bash
xfer upload ./release.zip
xfer upload ./release
xfer upload 'https://example.com/releases/release.zip'
DOCKER_DEFAULT_PLATFORM=linux/amd64 xfer upload bugsink/bugsink:2.7.3
xfer upload @/root/images.txt
```

本地存在的文件和目录优先。URL 先下载到执行机器，再以 URL 路径最后一段作为文件名上传；签名 URL 请用引号包住。不存在的本地文件路径或不明确的文件来源会报错。文件和目录可以额外指定七牛前缀，例如 `xfer upload ./release relay/release`。已有完整镜像中转可以复用，部分对象存在时报告缺失项并保留现状。

镜像首次准备的机器需要访问源 Registry 和 Kodo，拥有 Kodo 写权限，并提供 Docker、Bash、tar、zstd 和 SHA256 工具。指定 `DOCKER_DEFAULT_PLATFORM` 时，Docker 须支持按平台拉取、检查和导出（Docker API 1.49 或更新）。未指定平台时沿用 Docker 默认平台。对象键沿用旧布局，已有归档不会因选择另一平台而被替换。

## 从中转下载

```bash
# 普通文件保存到当前目录
xfer download release.zip

# 镜像校验下载后自动导入本机 Docker
xfer download bugsink/bugsink:2.7.3

# 批量下载并逐个导入
xfer download @/root/images.txt

# 指定镜像归档保存位置，同时导入 Docker
xfer download bugsink/bugsink:2.7.3 ./received

# 下载 files/ 下的普通文件到指定目录
xfer download ./received

# 显式读取旧对象前缀，保留归档文件
xfer download prefix mirror/images/docker/bugsink/bugsink/2.7.3.tar.zst ./archives
```

单个输入先查中转的精确普通文件，再查镜像归档。普通文件默认写当前目录，同名文件拒绝覆盖，接收普通文件无需 Docker。镜像从中转下载 `.tar.zst`、`.ref` 和 `.sha256`，校验对象大小、ETag、SHA256 和 zstd/tar 完整性后执行 `docker load`，需要 Docker 和 zstd。镜像默认归档保存在 Xfer 数据目录的 `workflow/download/`，导入失败会显示保留路径。显式 `prefix` 模式下载指定范围，保留归档供自行处理。

中转缺少镜像时会提示使用 `xfer upload` 准备。若 Linux 无法连接 Docker Hub，在能连通的机器执行 `xfer upload`，两端使用相同 Bucket 和前缀，Linux 再执行 `xfer download`。远端对象在接收完成后保留。

三个命令的 `@` 都表示镜像列表。列表每行一个镜像，忽略空行和以 `#` 开头的注释。执行前检查全列表的格式，随后按顺序处理，逐项显示结果，遇到失败显示对应镜像并停止。已完成的上传、Docker 导入或 Hub 推送保留。

```text
# images.txt
bugsink/bugsink:2.7.3
node:20-bookworm
```

### Upload, download and Hub workflow

`xfer upload` recognizes existing local files/directories, HTTP(S) file URLs and Docker image references. URL files are fetched on the executing machine and uploaded using the final URL path component as the filename. Images are pulled, packed and uploaded to the configured Kodo relay. Use `DOCKER_DEFAULT_PLATFORM=linux/amd64` to select the platform. Platform-specific inspection and export require Docker API 1.49 or later. Existing complete image archives are reused. Incomplete object sets are reported and preserved.

`xfer download filename` receives an exact relay file into the current directory and refuses local overwrites. An image reference downloads the archive and sidecars, verifies ETag, size, SHA256 and zstd/tar integrity, then loads it into local Docker. Images require Docker and zstd. Archives are retained under the Xfer data directory by default. An explicit destination keeps the archives there as well as importing them. Explicit `download prefix` mode saves objects as files.

`xfer hub image` checks Kodo first, downloads and verifies an existing archive, imports it and pushes it to the configured Hub. When the complete image object set is absent, it pulls from the source registry and pushes to Hub. Authentication, network, partial-object and integrity failures stop processing. `upload @images.txt`, `download @images.txt` and `hub @images.txt` process one image per line, ignore blank/comment lines, report each result and stop at the first failure. Completed operations remain in place.

A machine preparing new relay images needs registry connectivity, Kodo write access, Docker, Bash, tar, zstd and a SHA256 tool. A receiving machine can download existing images using Kodo connectivity. When Linux cannot reach the registry, run `upload` on a machine that can, then run `download` on Linux using the same bucket, prefix and image reference.

## 推送到 Harbor

升级到 Relay 0.3.0 时，请把脚本和别名中的 `xfer harbor` 改为 `xfer hub`。镜像相关命令需要 Docker 和 zstd。

1. 在两端运行 `xfer init`，选择 **七牛 Kodo**。填写 AK、SK、Bucket、对象前缀和 Harbor 地址。对象前缀可按回车使用默认值 `xfer`。该分支生成 Hub 所需的 `workflow.json`。
2. SSH/SFTP 分支只配置文件传输并写入 `config.yaml`。已完成 SSH/SFTP 配置的用户也需要再运行一次 `xfer init`，选择 **七牛 Kodo**，完成上述配置。
3. 推送前在运行 Hub 命令的设备上执行 `docker login <你的 Harbor 地址>` 登录。

```bash
xfer hub nginx:alpine
xfer hub --project public @/root/images.txt
xfer hub ./data/download/xxx.tar.zst --project public
```

镜像名优先查询七牛中转，命中后校验下载并导入，再推送 Hub。整个镜像键族缺失时，从源 Registry 拉取后推送。权限、网络、半套对象或校验错误会停止处理。默认目标形如 `<Harbor 地址>/public/docker/nginx:alpine`。`-p` 和 `--project` 可放在镜像、归档或列表前后，只覆盖本次目标项目。项目优先级依次为本次参数、`workflow.json` 的 `harborProject`、`public`。项目名限 1–255 个字符，以小写字母或数字起止，分隔符 `.`、`_`、`-` 必须位于字母或数字之间。推送镜像使用 tag，digest 引用会被拒绝。运行 `xfer hub --help` 查看用法。

环境变量 `HARBOR_PROJECT` 不覆盖上述项目优先级。

## 开发与验收

```bash
make build
./dist/xfer version
make check
```

`make check` 检查 Go 格式、Bash 语法、`go vet` 和测试，不访问真实七牛或 Harbor。应用代码与测试放在 `apps/relay/`，根目录统一管理构建和 Go 依赖；Relay 使用根 Go module，Sync 保留独立模块。目录约定、更多命令和真实环境验收步骤见[开发指南](docs/development.md)。

可运行 `python3 apps/relay/scripts/test-first-use.py` 复验本地 SSH/SFTP、安装与初始化链路；真实云权限和传输需使用独立授权环境另外验证。

## Xfer Relay：中转机与本机

Relay 用一台能访问源文件的中转机把制品放进七牛 Kodo，再由目标本机取回。两端使用同一个隔离 bucket 和前缀；AK/SK 只写入各自的 `xfer init` 配置，不放进命令、仓库或 Compose 文件。

新用户可使用上方官网安装器。开发者也可从源码安装：

```bash
git clone https://github.com/ivlb/xfer.git
cd xfer
make install
xfer version
```

中转机：

```bash
xfer init                 # 选择七牛 Kodo，填入中转机凭证和 relay 前缀
xfer upload ./release relay/2026-12-07/release
```

目标本机：

```bash
xfer init                 # 选择同一 bucket，使用只读凭证和同一前缀
xfer download prefix relay/2026-12-07/release ./release
```

先在隔离前缀用小文件验证 `sha256` 和目录内容，再清理这次测试创建的对象。`doctor` 只检查本地配置，不代表真实 Kodo 权限或网络已验证。

## Xfer Sync：Hub 收镜像后分发

Sync 已迁入本仓 [apps/sync](apps/sync/README.md)，Go 模块直接放在该目录。Relay CLI 位于 apps/relay，官网位于 apps/web；总品牌为 Xfer，三个产物保留独立构建和版本身份。

```sh
make check build                         # Relay CLI 与安装生命周期
make web-build                           # 官网 -> apps/web/dist
make sync-setup sync-check sync-test-race sync-build
make sync-image LOCAL_IMAGE=xfer-sync:3.0.0
XFER_SYNC_TEST_IMAGE=xfer-sync:3.0.0 make sync-test-container sync-test-notification
```

Sync 模块名、二进制和镜像统一为 xfer-sync，使用独立的 VERSION/CHANGELOG。运行配置见 [Sync 部署指南](apps/sync/docs/deployment.md)。根 `make check` 只检查 Relay；Sync 使用独立 `make sync-check`。

公网 `xfer.vlb.cn` 使用 Cloudflare Workers、GitHub Releases 和 GHCR；国内 `xfer.helibin.com` 使用自建 Web 容器、Gitea Releases 和 Harbor。两个站点分别发布，国内域名需要先配置 DNS、TLS 和反向代理。入口、标签、制品校验及回滚见[双站发布](docs/ci.md#取用与部署)。

[来源与授权说明](apps/sync/SOURCE.md)保留原始提交与作者归属。统一命名候选尚未发布，当前配置需搭配当前源码构建的镜像。旧固定版本使用其发布 revision 的配置与入口，更名和数据卷复用见[部署说明](apps/sync/docs/deployment.md)。云 Registry、真实 Kodo、群机器人与各部署环境应分别验证。
