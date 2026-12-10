# Sync 首步与 Kodo 两命令交付

基线为已验收的 `e52e7ac2fa4a656edc263d836aa7a0fa8b8c4904`，实现提交为 **`f73cbf23e727cf1e13d7664b40b5b1753b418238`**。本地候选为 **`0.1.0-local.20261211.1`**，四个平台归档中的 `release.json` 和二进制版本均绑定该实现提交；报告、截图和验收脚本另作证据提交，不改变候选运行代码。

本地预览保留在 **http://127.0.0.1:4174/**，Sync 入口为 [/#sync](http://127.0.0.1:4174/#sync)，Kodo 折叠区位于 [/#transfer](http://127.0.0.1:4174/#transfer)。沿用既有 HTTP 服务（PID 62557，目录 `/tmp/xfer-bilingual-preview-20261208`），没有新建会随 Worker 关闭的服务终端。所有归档及安装器仅供本机预览，没有 push、公开发布、生产部署、真实云数据写入或仓库访问权限变更。

## 实际行为

- 中英 Sync 第一步默认显示短标题、一句明确的版本替换提示与单行 `docker pull hub.vlb.cn/public/xfer-sync:REPLACE_WITH_PUBLISHED_VERSION`。占位值是可见的普通文本，不使用会被 HTML 或 shell 解释成重定向的尖括号；页面明确说明该占位标签不能直接拉取，没有声称某个公开标签已发布或已通过匿名拉取。
- 本地 linux/amd64 归档的下载、SHA256 校验、`docker load`、架构检查及旧 `registry-sync:1.3.1` 兼容链接全部保留在默认关闭的原生 `details` 中。视觉延续原有深色背景、绿色强调、排版与间距，默认内容只承担选择已发布版本这一项操作，细节按需展开。
- Kodo 两个复制块精确为 `xfer upload ./hello.txt` 与 `xfer download ./received`。说明文字要求发送端先准备 `hello.txt`，两端使用已有配置中的 Bucket 和前缀，并明确 `./received` 是接收端的本地目的目录，结果为 `./received/hello.txt`，普通文件不依赖 Docker。
- 原来无显式前缀的文件/目录上传写入 `$QINIU_PREFIX/files/YYYYMMDD/`，而单参数 `download ./received` 被误作镜像引用。新版普通文件默认对象范围改为 **`$QINIU_PREFIX/files/`**；目录接收只枚举该完整前缀，先校验对象 key，再以 key 列表下载到私有暂存目录，并开启 qshell hash/size 检查，去掉这段命名空间后写入接收目录。它不会请求整个 Bucket、相邻前缀或镜像范围。
- 本地接收使用 `os.OpenRoot` 限制目录范围，预检查已有目的文件与符号链接父目录，发布用 `O_EXCL`，不覆盖同名文件。qshell 报失败、失败清单非空、缺少文件、非普通文件或对象 key 越界时返回失败；下载失败发生在写入目的文件之前。多个文件发布遇到后续本地 I/O 失败时可能保留此前成功接收的文件，不承诺整个目录事务回滚。
- 显式上传前缀、`download prefix ...`、镜像、`@list` 和 SSH 按文件名下载保持原入口。旧日期目录和其他旧对象没有迁移或删除，仍可通过显式 `prefix` 读取。未加 `./` 的裸名称继续按既有镜像语法解析，SSH 文件名分支保持独立。

## 候选与安装

四个平台均可在 `/releases/0.1.0-local.20261211.1/` 下载，每个 `.tar.gz` 有对应 `.sha256`。完整哈希和构建元数据见 [candidate-manifest.json](evidence/kodo-sync-20261211/candidate-manifest.json)。

```sh
curl -fsSL http://127.0.0.1:4174/install.sh | sh
```

验收使用自定义隔离安装目录 `/tmp/xfer-kodo-sync-local-20261211/bin space/`，实际从上述 HTTP 安装器安装并运行 CLI；没有修改用户的系统 PATH 或 shell 配置。macOS Intel 原生执行成功，其他三个包完成交叉构建、HTTP 下载、归档 SHA256、机器格式、Go build info 和 `release.json` 一致性校验，本次没有在另外三个平台原生执行。

固定 `.3` 的四套归档与校验文件、Sync 归档与校验文件共 10 个资产，均通过本地和 HTTP 内容哈希比对，保持原字节，见 [preserved-assets-final.log](evidence/kodo-sync-20261211/preserved-assets-final.log)。原先全部 `apps/web/dist` 生成资产已备份到 `/tmp/xfer-before-kodo-sync-20261211`，构建使用 `--emptyOutDir false` 保留旧文件；新页面、预览安装器及最新包留在原工作区的 dirty 生成目录，没有把这些既有 dirty 资产纳入实现提交。

## 运行证据

| 实际命令 | 退出 | 证据与含义 |
| --- | --- | --- |
| `make check` | 0 | [make-check-final.log](evidence/kodo-sync-20261211/make-check-final.log)：格式、shell 语法、vet、全部 Go 测试和安装器生命周期通过 |
| `make build` | 0 | [make-build.log](evidence/kodo-sync-20261211/make-build.log) |
| `XFER_RELEASE_BASE_URL=http://127.0.0.1:4174/releases make web-build` | 0 | [web-build.log](evidence/kodo-sync-20261211/web-build.log)，Vite 产物及固定候选预览安装器 |
| `aistd doctor --dir .` | 0 | [doctor.log](evidence/kodo-sync-20261211/doctor.log)，仅核验固定标准快照完整性 |
| `go test -count=1 ./apps/relay/internal/cli -run 'TestWorkflowDirectoryPreparesQshell\|TestWorkflowCleanup'` | 0 | [targeted-go.log](evidence/kodo-sync-20261211/targeted-go.log)：自动准备 qshell 的新目录入口、镜像清理和旧前缀入口；新增加的测试在全量检查后单独运行 |
| `go test -race -count=1 ./apps/relay/internal/cli ./apps/relay/internal/storage/sftp` | 0 | [relay-race.log](evidence/kodo-sync-20261211/relay-race.log) |
| `VERSION=0.1.0-local.20261211.1 PLATFORMS='darwin/amd64 darwin/arm64 linux/amd64 linux/arm64' make web-release` | 0 | [package.log](evidence/kodo-sync-20261211/package.log) 与候选 manifest |
| `python3 apps/web/scripts/test-release.py --base http://127.0.0.1:4174 --version 0.1.0-local.20261211.1 --commit f73cbf23e727cf1e13d7664b40b5b1753b418238 --directory /tmp/xfer-kodo-sync-local-20261211` | 0 | [release-http.log](evidence/kodo-sync-20261211/release-http.log)：四包真实 HTTP 下载与校验、Intel Mac 自动安装、version 和 `doctor --json` |
| `python3 apps/relay/scripts/test-kodo-receive.py --binary '/tmp/xfer-kodo-sync-local-20261211/bin space/xfer'` | 0 | [kodo-installed.log](evidence/kodo-sync-20261211/kodo-installed.log)：安装后的 CLI、两个不同工作目录、精确两命令、bucket/prefix、SHA、路径和覆盖保护 |
| `python3 docs/evidence/kodo-sync-20261211/legacy-regression.py '/tmp/xfer-kodo-sync-local-20261211/bin space/xfer'` | 0 | [legacy-regression.log](evidence/kodo-sync-20261211/legacy-regression.log)：安装后镜像下载、`@list` 下载/上传及旧镜像 key 映射 |
| `python3 apps/relay/scripts/test-first-use.py --installed-binary '/tmp/xfer-kodo-sync-local-20261211/bin space/xfer' --qshell-cache /tmp/xfer-qshell-proxy-full.tar.gz` | 0 | [relay-installed.log](evidence/kodo-sync-20261211/relay-installed.log)：隔离 SFTP、SSH 文件名入口、冲突/路径/篡改、恢复、Ctrl+C 130、30 秒超时、官方固定 qshell 缓存校验和真实向导 |
| `python3 docs/evidence/kodo-sync-20261211/browser-check.py 206d62a7-77f0-4173-abd5-42c651ad6985` | 0 | [browser.log](evidence/kodo-sync-20261211/browser.log)：中英 × 1440/390px、默认/展开、16 次实际系统剪贴板对比、Enter 折叠操作、小屏代码键盘滚动、无页面溢出、console 无错误 |
| `python3 apps/web/scripts/test-sync-guide.py 206d62a7-77f0-4173-abd5-42c651ad6985` | 0 | [sync-guide.log](evidence/kodo-sync-20261211/sync-guide.log)：从 DOM 取出折叠归档命令，真实 HTTP 下载、SHA256、docker load、linux/amd64；隔离 Compose 配置、check、启动 healthy、live/ready HTTP 200，随后仅移除本次临时项目与卷 |

Kodo 验收使用**文件系统支撑、记录参数的 qshell 替身**，实现位于验收脚本中，日志包含每次 provider 操作（account 凭据未记入审计）。发送目录与接收目录不同，发送端 `hello.txt` 的对象为 `team/transfer/files/hello.txt`，接收端为 `received/hello.txt`；对象和本地内容 SHA256 均为 `ea5a1ac1a9510e1e3c3af5fdf0e7c5433c37a4aaadac61573dfaae2797d5dcbd`。相邻命名空间与镜像对象未被接收；既有本地文件保持不变，重复上传未覆盖已存对象；越界 key、`..`、符号链接父目录与返回 0 但失败清单非空的部分下载全部被阻止。普通文件测试把 `docker` 和 `zstd` 替换为退出 99 的不可用程序，仍成功，证明该文件路径不依赖它们。实际官方 qshell 2.22.1 的参数帮助也已核对并保存在 [qshell-options.log](evidence/kodo-sync-20261211/qshell-options.log)。

旧镜像/list 验收的 qshell、Docker 和 zstd 均为替身，覆盖参数解析、key 映射和摘要检查；没有把它记作真实镜像传输。SSH 验收使用本地隔离 SFTP 服务。Sync 使用实际已有本地归档与 Docker，Compose 网络设为 internal、取消宿主端口绑定，不访问真实 Registry。

## 截图与兼容边界

完整截图保存在 [evidence/kodo-sync-20261211](evidence/kodo-sync-20261211)，命名为 `sync-{zh,en}-{1440,390}-{default,expanded}.png` 和 `kodo-{zh,en}-{1440,390}-{default,expanded}.png`，共 16 张。示例：[中文 Sync 390 默认](evidence/kodo-sync-20261211/sync-zh-390-default.png)、[英文 Sync 1440 默认](evidence/kodo-sync-20261211/sync-en-1440-default.png)、[中文 Kodo 390 展开](evidence/kodo-sync-20261211/kodo-zh-390-expanded.png)、[英文 Kodo 1440 展开](evidence/kodo-sync-20261211/kodo-en-1440-expanded.png)。Kodo 展开截图额外以 [reframe-kodo.py](evidence/kodo-sync-20261211/reframe-kodo.py) 重取，包含折叠标题和两个命令。

第一次 1440px 自动指针点击没有命中按钮；注入的只读事件追踪确认 click 落在 HTML 根元素，实际 Enter 激活则触发原有 command 事件并正确更新剪贴板。因此最终通过项是**真实键盘激活 + 系统 pbpaste 逐字对比**，不把该指针尝试记作通过，也没有据此修改产品复制逻辑。失败记录见 [browser-pointer-attempt.log](evidence/kodo-sync-20261211/browser-pointer-attempt.log)。

其他中间失败均保留：初次 `make check` 因安装器测试夹具仍引用 `.3`，同步候选版本后通过；首次 release 校验传入短 SHA，改为完整 SHA 后通过；旧镜像回归的初版 Docker 替身输出不是 tar，改为生成合法空 tar 后通过。这些分别在 `make-check.log`、`release-http-attempt.log` 和 `legacy-fixture-attempt.log` 中可查。

本次未验证真实 Kodo API、签名鉴权、网络、云端读写权限、真实云上同名对象竞争；没有验证公开 Sync 标签匿名拉取或真实 Hub/ACR/TCR/Webhook 复制；没有在其他三个发行平台原生运行，没有人工屏幕阅读器验收或独立安全审查。保留这些边界供协调者决定后续验收。

### Modern Web Guidance

- **`html`**：我使用原生 `details` 并将 `summary` 放在首个子节点，保留浏览器的焦点与键盘行为（“place `<summary>` as the *first* child of `<details>`”）。
- **`content-first-noise-reduction`**：我将归档加载和兼容细节放在默认关闭的披露区域，主路径保持一行镜像命令（“It starts closed, and its `summary` works with the keyboard and screen readers without JavaScript.”）。
