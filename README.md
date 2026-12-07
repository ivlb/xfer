# Xfer

`xfer` 通过七牛 Kodo 中转文件、目录和 Docker 镜像，也可将镜像推送到 Harbor。

## 第一步：安装

打开终端。先选一种安装方式，不需要两种都跑。

**想使用新的配置向导？** 当前先从源码安装。在这个仓库的根目录运行下面的命令，需要 Go 1.24 或更高版本：

```bash
make install
```

没有 `make` 时，可用 `bash install.sh`。默认安装到 `~/.local/bin`，不会要求 `sudo`。

**只想试官网安装？** 截至 2026 年 11 月 20 日，官网只发布了 Intel Mac 的 `0.1.0-preview.1`，尚未包含本文的新向导和新版卸载逻辑。`uname -sm` 显示 `Darwin x86_64` 时可运行：

```bash
curl -fsSL https://xfer.vlb.cn/install.sh | sh
```

两种方式安装后，都在终端检查：

```bash
export PATH="$HOME/.local/bin:$PATH"
xfer version
```

看到 `xfer` 和版本号就表示安装成功；源码构建可能显示 `xfer dev`。`export` 只对当前终端生效，要让以后打开的终端也能找到它，可把这一行加到 `~/.zshrc`（zsh）或 `~/.bashrc`（Bash）。

## 第二步：配置七牛

先在七牛控制台准备一个你有读写权限的对象存储空间，以及对应的 Access Key 和 Secret Key。上传、下载还需要安装七牛的 `qshell`；先运行 `qshell version`，确认终端能找到它。第一次建议用测试空间，不必安装 Docker 或 zstd。

```bash
xfer init
```

1. 用 **↑ / ↓** 选中「七牛 Kodo」，按 **回车**。不用输入编号。
2. 按提示粘贴 **AK** 和 **SK**，分别按回车。输入不显示是正常的。
3. 填 **Bucket**（七牛控制台显示的空间名称，不是下载网址）。**对象前缀**相当于空间里的一个目录；第一次可以直接回车使用 `xfer`。
4. 暂时不用 Harbor，在「Harbor 地址」处直接回车。看到「已保存七牛配置」即完成；需要取消时按 **Ctrl+C**。

配置按当前用户保存，换目录也能用，不需要项目 `.env`。AK/SK 存在权限为 `0600` 的本地明文 `workflow.json` 中，请勿分享。默认位置是 macOS 的 `~/Library/Application Support/xfer/` 或 Linux 的 `~/.config/xfer/`（支持 `XDG_CONFIG_HOME`），也可用绝对路径 `XFER_HOME` 隔离。旧版使用 `.env` 的用户升级后需重新初始化一次；旧文件不会被自动导入或删除。`put/get` 使用独立的 `config.yaml`。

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

| 想做什么 | 从源码安装 | 官网新版安装器发布后 |
| --- | --- | --- |
| 升级 | 更新仓库后再运行 `make install` | 重跑原安装命令，安装官网 `latest` |
| 回退 | 从所需版本的源码运行 `make install` | 用 `XFER_VERSION` 指定仍可下载的版本 |
| 卸载 | 在仓库根目录运行 `make uninstall` | 使用 `--uninstall` 参数 |

**回退示例**：指定官网上仍有安装包的版本，不需要先卸载。

```bash
curl -fsSL https://xfer.vlb.cn/install.sh | XFER_VERSION=0.1.0-preview.1 sh
```

**卸载**：当前请在仓库根目录运行 `make uninstall`。新版官网脚本发布后，也可以用下面的命令：

```bash
curl -fsSL https://xfer.vlb.cn/install.sh | sh -s -- --uninstall
```

自定义过 `XFER_INSTALL_DIR` 时，升级和卸载都要传入原来的目录。卸载只移除二进制，保留配置、密钥和数据。新版安装器在校验或构建失败时保留旧版，不会覆盖同名的其他程序、链接或目录。

## 常见报错

| 看到什么 | 怎么做 |
| --- | --- |
| `xfer: command not found` | 先执行第一步的 `export PATH=...`，再用 `command -v xfer` 确认运行的是哪一个文件。 |
| `release not found` 或 `404` | 该版本或平台的安装包未发布。先检查 `uname -sm`，不要重复执行同一命令；可以改走源码安装。 |
| `xfer init` 还要求选择 `.env` 目录 | 运行的是旧版。先安装仓库里的新版本，再运行 `xfer init`。 |
| 找不到 `qshell` 或七牛鉴权失败 | 先用 `qshell version` 检查工具，再核对 AK/SK、Bucket 和读写权限。`xfer init` 保存成功不代表已联网验证密钥。 |

## 上传

```bash
xfer upload /root/a.zip
xfer upload /root/release
xfer upload nginx:alpine
xfer upload @/root/images.txt
```

文件和目录可额外指定七牛前缀；不指定时默认使用 `$QINIU_PREFIX/files/YYYYMMDD/`。上传镜像时，先使用本地镜像，缺失才拉取；只有上传全部成功后，才清理本次自动拉取的镜像及临时包。已有镜像、失败的产物和用户传入的源文件不会删除。设置 `DELETE_LOCAL_AFTER_UPLOAD=0` 可以保留本次产物。

## 下载

```bash
xfer download nginx:alpine
xfer download @/root/images.txt ./data/download
xfer download prefix ovlb/mirror/images/docker/nginx/
```

已有七牛对象路径及 `.tar.zst`、`.ref`、`.sha256` 格式不变，无需迁移。

## 推送到 Harbor

镜像相关命令需要 Docker 和 zstd。推送前，在 `xfer init` 中填好 Harbor 地址和项目，并用 `docker login <你的 Harbor 地址>` 登录。

```bash
xfer harbor nginx:alpine
xfer harbor @/root/images.txt
xfer harbor ./data/download/xxx.tar.zst
```

镜像名按本地 Docker、七牛镜像包、公网拉取的顺序查找。目标形如 `$HARBOR_REGISTRY/$HARBOR_PROJECT/docker/nginx:alpine`。兼容子命令支持 `xfer upload --help`、`xfer download --help` 和 `xfer harbor --help`；根命令帮助使用 `xfer help`。

## 开发与验收

```bash
make build
./dist/xfer version
make check
```

`make check` 检查 Go 格式、Bash 语法、`go vet` 和测试，不访问真实七牛或 Harbor。应用代码与测试放在 `apps/xfer/`，根目录统一管理构建和 Go 依赖；这是当前单 Go module 的应用目录布局。目录约定、更多命令和真实环境验收步骤见[开发指南](docs/development.md)。

## Xfer Relay：中转机与本机

Relay 用一台能访问源文件的中转机把制品放进七牛 Kodo，再由目标本机取回。两端使用同一个隔离 bucket 和前缀；AK/SK 只写入各自的 `xfer init` 配置，不放进命令、仓库或 Compose 文件。

新用户请从源码安装当前 Relay 向导（公开 `0.1.0-preview.1` 安装包仍是旧版，不包含新向导）：

```bash
git clone https://github.com/helibin/xfer.git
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

Sync 是可选的第三方 Registry Sync 服务：Hub 收到 OCI 镜像事件后，按路由把匹配的 tag 分发到配置的目标仓库。下面是自包含的最小 Compose 形状，沿用 Registry Sync 1.3.1 的 `serve`、`/etc/registry-sync/config.yaml` 和持久化队列约定；请把镜像地址替换成你实际获得并核验过的 1.3.1 镜像引用，所有密钥只放在本地 `.env`。

`config.yaml`：

```yaml
CONFIG_VERSION: 1
HTTP:
  LISTEN: ":8080"
  METRICS_TOKEN_ENV: METRICS_TOKEN
  ADMIN_TOKEN_ENV: ADMIN_TOKEN
  MAX_BODY_BYTES: 1048576
STORAGE:
  PATH: /var/lib/registry-sync/queue.db
WORKERS: {SYNC: 2, NOTIFY: 1, TASK_TIMEOUT: 30m, MAX_ATTEMPTS: 3}
SOURCES:
  - ID: hub
    REGISTRY: hub.example.com
    USERNAME_ENV: HUB_USERNAME
    PASSWORD_ENV: HUB_PASSWORD
    WEBHOOK_TOKEN_ENV: HUB_TOKEN
    PROVIDERS:
      - TYPE: zot
        EVENT_SOURCE: https://hub.example.com
        EVENT_TYPE_PREFIX: zotregistry
TARGETS:
  - ID: mirror
    REGISTRY: registry.example.com
    USERNAME_ENV: MIRROR_USERNAME
    PASSWORD_ENV: MIRROR_PASSWORD
POLICIES:
  - ID: public-images
    ENABLED: true
    SOURCE: hub
    REPOSITORIES: ["public/**"]
    TAGS_INCLUDE: ["*"]
    DESTINATIONS: [{TARGET: mirror, STRIP_PREFIX: "public/", PREFIX: "public/"}]
```

`compose.yaml`：

```yaml
services:
  sync:
    image: ${REGISTRY_SYNC_IMAGE:?Set REGISTRY_SYNC_IMAGE}
    user: "65532:65532"
    env_file: .env
    environment: {REGISTRY_SYNC_CONFIG: /etc/registry-sync/config.yaml}
    volumes:
      - ./config.yaml:/etc/registry-sync/config.yaml:ro
      - queue:/var/lib/registry-sync
    ports: ["127.0.0.1:8080:8080"]
    read_only: true
    tmpfs: ["/tmp:mode=1777,size=32m"]
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    command: [serve]
volumes:
  queue: {} # named volume; the image runs as UID 65532
```

`.env` 至少设置 `REGISTRY_SYNC_IMAGE=hub.vlb.cn/public/registry-sync:1.3.1@sha256:2ec8484e6b2d480369c38cd6e7d7a425bb913795059c27cba103b4ad1ae1daa8`、`METRICS_TOKEN`、`ADMIN_TOKEN`、`HUB_TOKEN`、`HUB_USERNAME`、`HUB_PASSWORD`、`MIRROR_USERNAME` 和 `MIRROR_PASSWORD`。容器绑定 `127.0.0.1:8080` 时仅本机可访问；Webhook 必须通过反向代理或同机网络暴露到 Hub 可达的 HTTPS 路径，并转发到 `/v1/events/zot/hub`。用固定 digest 部署；`docker compose up -d` 后检查 `docker compose ps`、`curl http://127.0.0.1:8080/health/live` 和 `curl http://127.0.0.1:8080/health/ready`。Webhook 路由、tag 过滤和目标前缀必须与实际 Hub/Registry 的事件格式一致；本仓库不复制私有配置，也不宣称已替你完成云端推送或通知验收。
