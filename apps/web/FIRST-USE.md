# 官网首次使用体验

基线：`873852e8f68aefe820b32ce5e6305b0354f49184`。本地分支：`fix/xfer-first-use-zh`；原 `fix/xfer-install-copy` 保留。

当前默认 Sync 路径已改为公开固定镜像 `hub.vlb.cn/public/registry-sync:1.3.1@sha256:2ec8484e6b2d480369c38cd6e7d7a425bb913795059c27cba103b4ad1ae1daa8`（Linux amd64），无需克隆 GitHub main；完整运行证据见文末「公开镜像路径续验」。下方源码构建记录属于首轮历史验证，不再是公开用户的默认路径。

## 实看与设计约束

2026-12-07 用 Orca 浏览器打开线上站点。桌面首屏只有英文口号、源码安装和工作流入口，无法直接判断 Relay / Sync；390×844 首屏终端图覆盖正文与按钮，产品选择仍在首屏之外。

- 视觉意图：保留 Xfer 深色、荧光绿、等宽终端语言，用有方向的真实流程承担视觉焦点，减少营销文字。
- 内容顺序：首屏选择任务 → Relay 两端准备、安装、上传、下载验证 → Sync 构建、配置、启动、Hub Webhook 与结果验证 → 源文档。
- 交互意图：首屏轻量入场、路径 hover 位移、原生平滑锚点；减少动态效果时关闭所有位移和平滑滚动。不加入装饰性滚动动画。
- 页面边界：仅官网与浏览器回归；不改 Relay / Sync 实现、归档、latest 指针、校验和、安装器或托管 AISTD 快照。
- 颜色沿用语义变量 `--bg / --surface / --ink / --muted / --line / --lime`，补充 `--on-accent / --code-bg`；深浅主题共用结构。按钮最小 44px、焦点环 3px；间距采用 4/8/12/16/24/32/40/48/64。
- 字体：系统无衬线含中文回退，代码 SFMono/Consolas/monospace；正文 16px/1.75，标题按视口缩放，中文不使用英文负字距。
- 桌面最大内容宽 1200px；窄屏 20px 边距，路径纵向排列。代码区域 `min-inline-size:0` 与内部横向滚动，复制按钮在代码之外。
- 导航始终可见，用一个语义 nav 在窄屏换行，不使用抽屉，避免隐藏链接与额外焦点状态。复制成功与失败使用同一个可见 live region，不把错误伪装成成功。
- 静态站无加载、空数据或禁用状态；复制失败提示手动选择；深浅主题、窄屏、键盘、长命令为验收状态。

## 命令来源与验证边界

Relay 核对根 README、`apps/relay/internal/cli/compat.go`、上传/下载脚本与实际 `xfer help`、`upload --help`、`download --help`。根 `--help` 返回 INVALID_CONFIG；正确入口为 `xfer help`。文件前缀下载不自动宣称 SHA256 验证，示例显式生成、取回并校验文件。

Sync 只读核对 `apps/sync/README.md`、`docs/public-deployment.md`、`docs/deployment.md`、`docs/harbor-webhook.md`、Dockerfile 与 Makefile。使用独立本地镜像 `registry-sync:1.3.1-xfer-local`、命名卷和 loopback 端口；示例凭据与端点为占位符，不表示 ACR/TCR 已接通。

## 验证记录

2026-12-07 在本机执行；本次仅本地提交与预览，未 push、发布、部署或操作真实云资源。

预览为 <http://localhost:4173/>（也可用 <http://127.0.0.1:4173/>），Orca 保留终端 `term_fb755ad1-4452-4a6b-bc2b-c4796a1ee478`，命令为 `npm --prefix apps/web run preview -- --host 127.0.0.1 --port 4173 --strictPort`。使用生产构建，不依赖开发 HMR。

| 检查 | 实际结果与边界 |
| --- | --- |
| `node --check apps/web/src/main.js` | 通过 |
| `make web-build` | 通过；保留既有 `--emptyOutDir false` 构建行为；入口 JS gzip 8.17KB、CSS gzip 2.75KB |
| `make check` | 通过：格式、shell、vet、Go 单测及安装生命周期；其中校验失败日志是安装器负例，整体退出码为 0 |
| `aistd doctor --dir .` | 通过固定标准快照完整性检查；不等于产品或云端验收 |
| `go run ./apps/relay help`、`upload --help`、`download --help`、`version` | 通过；官网不使用无效根 `--help`、不把兼容 download 写成 get 的 `-o` 语法 |
| `python3 apps/web/scripts/test-browser.py <Orca page id>` | 1440×900 与 390×844：每种 14 个复制按钮均真实点击，`pbpaste` 与对应代码内容逐字一致；10 组 shell 命令和 1 组 dotenv 每种各通过 `sh -n`；完整安装命令含引号逐字断言通过 |
| 复制出的 Compose / 配置 | `docker compose --env-file .env -f compose.yaml config --quiet` 通过；当前 `apps/sync` 的 `go run ./cmd/registry-sync check` 接受页面配置与占位环境变量，无网络/队列写入 |
| 指南与导航 | 两种尺寸均测试 Relay / Sync / 安装锚点，Tab 从 Relay 到 Sync、Enter 激活；首屏两个路径链接另通过键盘激活核对 |
| 窄屏与视觉 | 两路径底部分别在 y=578/766px，均在 844px 内；页面 scrollWidth=390；代码区域可内部滚动，复制按钮不覆盖代码；深浅主题已截图；200% 根字号无页面横向溢出 |
| 复制错误 | 临时令 Clipboard API 拒绝，界面明确显示「复制失败，请手动选择下方内容」；随后重新载入恢复真实 API |
| 控制台 | 两种尺寸及额外检查后，无控制台条目、无截断；未以屏幕阅读器进行人工验收 |
| 真实源码安装 | 当前仓库 `make install` 安装到独立临时 `source-bin`，实际运行 `xfer version` 得到 `xfer dev` 与帮助；没有改用户现有安装，也没有在向导输入凭据 |
| 真实官网安装/下载 | 当前官网 GET 安装器通过 `sh -n` 后，在另一临时 `preview-bin` 实际安装并执行得到 `xfer 0.1.0-preview.1`；浏览器从页面下载链接触发来自 `https://xfer.vlb.cn` 的 `xfer-darwin-amd64.tar.gz` 下载 |
| 兼容范围 | 与基线比较，Relay、Sync 源码、两种安装器、打包/渲染脚本及所有 release/latest 归档和校验文件均无改动；保留旧 dist 资源避免破坏已有引用 |

官网 GET 覆盖（归档及 `.sha256` 各自检查；latest 和固定版本分别检查）：

| 平台 | `latest` | `0.1.0-preview.1` |
| --- | --- | --- |
| darwin-amd64 | 两项 200，归档 7,100,545 bytes | 两项 200，归档 7,100,545 bytes |
| darwin-arm64 | 两项 404 | 两项 404 |
| linux-amd64 | 两项 404 | 两项 404 |
| linux-arm64 | 两项 404 | 两项 404 |

初次 urllib 默认请求收到 403；改用 curl GET 后确认上述真实状态，不把该 403 误判为全部产物不可用。浏览器快速连续操作时，Orca 对离屏元素的点击可能没有命中；回归先聚焦、关闭测试中的平滑滚动再点击，并实际读取系统剪贴板，不以 CLI 的 clicked 回执判定复制成功。初验中 Orca 的代码区 ArrowRight 自动化未观察到位移，当时只用实际 scrollLeft 和页面宽度验证内部滚动；该证据缺口已在下方「键盘滚动续验」用独立浏览器补齐，未把 Orca 回执当作位移证明。

原始检查摘要：[verification.txt](evidence/verification.txt)。本次未完整执行源命令中的远程 git clone + init 交互链，已保留获批完整复制字符串，并分别验证当前源码安装、命令语法和帮助；也未启动本示例的完整 Sync Compose 服务或真实推送。配置解析、静态配置 check 与健康检查步骤的可用性不代表真实 Hub/ACR/TCR 接入成功。

## 截图

- 线上：[桌面实际首屏](evidence/before-desktop.png)、[390×844](evidence/before-390.png)。
- 候选深色：[1440×900 首屏](evidence/after-desktop.png)、[390×844 首屏](evidence/after-390.png)、[390px 指南及代码区](evidence/after-390-guide.png)。
- 候选浅色：[1440×900 首屏](evidence/after-desktop-light.png)、[390×844 首屏](evidence/after-390-light.png)。

## Modern Web Guidance

使用 `modern-web-guidance@latest search` 检索 responsive code blocks、keyboard navigation menu、copy clipboard text，并 retrieve 以下四篇全文；未修改技能或托管标准文件。

- **`css-layout`**：我使用 `minmax(0, 1fr)`、可收缩代码容器及 `overflow:auto`，修复窄屏源布局，而不在 body 上掩盖溢出（“Do NOT use `overflow: hidden` to mask layout issues”）。
- **`navbar`**：我让同一个 nav 在窄屏自然换行，保留普通链接的 Tab 顺序，省掉抽屉与重复导航（“Use one `<nav>` landmark for narrow and wide layouts.”）。
- **`copy-button`**：我以 `command`/`commandfor` 绑定代码目标，使用 Async Clipboard；缺少 CommandEvent 时仅注册 click fallback，成功和失败都给可见 live region 反馈（“Register only one of the two paths so a click never copies twice.”）。
- **`accessibility`**：我统一 zh-CN 元数据与正文，提供跳转主内容、可见焦点和44px按钮，并保持缩放下自然重排（“Do declare the page's human language”）。

## 剩余验收

真实 Kodo 权限/网络、Harbor/Zot 到 Webhook 的可达性、ACR/TCR 写入与多架构镜像复制、云端 digest、真实屏幕阅读器、非 Chromium 浏览器仍需各自测试。此变更不承诺这些通过；示例全部保持占位符。上线审批、生产部署与最终视觉批准由协调者/用户处理，本地预览持续保留。

## 键盘滚动续验

2026-12-07，继续 `fix/xfer-first-use-zh`，基于首轮候选 `243aa90b0d4235f9babfda0646bd4f9c46d30316`。不添加自定义方向键监听或模拟滚动：现有 `pre tabindex="0"`、`overflow:auto`、3px `:focus-visible` 原生行为保留，仅补充 `role="region"`，使每个滚动区的既有 aria-label 有明确可命名语义。

### 诊断与差异

- Orca/Electron 45.4.1（Chrome 156）中，从源码复制按钮按真实 Tab 后，`activeElement` 为 PRE、`:focus-visible=true`、outline 为 `rgb(201,245,106) solid 3px`。可信键盘事件确实抵达 PRE：`key=ArrowRight`、`code=ArrowRight`、`isTrusted=true`、`defaultPrevented=false`，但 `scrollLeft=0`；可视宽348px、内容宽935px。390px移动及非移动视口均观察到该差异，不是只看 pressed 回执，也不是焦点还在按钮。
- 因此使用本机已安装的独立 Chromium 148.0.7778.96 + Playwright 对照相同 localhost 页面；实际 Tab 到达 PRE，原生 ArrowRight 使内容向左可见移动、scrollLeft 达40px，ArrowLeft 返回0。修复前即能重现这一成功结果，说明没有证据要求在官网加入自定义按键模拟；差异位于 Orca/Electron输入或默认动作实现，未进一步修改/诊断 Orca 内部代码。
- 初次 Playwright 默认寻找未安装的 Chromium 1252，未下载新浏览器，改用已有的1223缓存可执行文件。回归首次过早反向按键与原生滚动动画发生竞争，已改为先等待实际位移及连续4帧位置稳定，再按左键；避免把动画中途1px当作充分位移。

### 最终运行证据

新增 [test-keyboard.mjs](scripts/test-keyboard.mjs)，从每个对应复制按钮按 Tab 到达滚动区，检查可访问名称、region角色、焦点、焦点环、可信方向键、实际scrollLeft、文本x坐标及页面宽度，不通过JS设置scrollLeft来通过测试。

本机重跑命令：

```sh
PLAYWRIGHT_MODULE=/Users/macadmin/.npm/_npx/9833c18b2d85bc59/node_modules/playwright \
PLAYWRIGHT_EXECUTABLE=/Users/macadmin/Library/Caches/ms-playwright/chromium_headless_shell-1223/chrome-headless-shell-mac-x64/chrome-headless-shell \
node apps/web/scripts/test-keyboard.mjs
python3 apps/web/scripts/test-browser.py b533e386-8b20-450e-9985-c11540ece052
```

这两个环境变量只引用本机已有工具，无新增依赖或锁文件。其他环境已安装Playwright时可直接运行 `node apps/web/scripts/test-keyboard.mjs`。

- 1440×900：1个实际溢出的代码区，原生右方向键移动38px、左方向键归0，页面宽1440px。
- 390×844窄窗口和移动视口：各12个实际溢出代码区全部通过，右方向键移动15–40px（短溢出用尽剩余范围），源码完整安装命令移动40px；左方向键全部归0，页面宽始终390px。其余未溢出代码块不要求滚动。
- 所有25个用例均由实际键盘事件驱动，同时核对文本横坐标减少，证明可见内容发生位移；未出现pageerror。
- 另重跑Orca两种尺寸的全部28次真实系统剪贴板比对、适用sh语法、Relay/Sync/安装锚点、Tab/Enter导航、主题、页面溢出、控制台、Compose解析与当前Sync只读check，全部通过。
- `node --check`（主页面及新增测试）、`make web-build`、`aistd doctor --dir .`、`git diff --check`通过；预览终端持续运行，HTTP200。本轮未重跑与单行语义属性无关的Go全量测试；首轮`make check`结果仍保留。

新增截图：[Tab到达的390px代码区](evidence/keyboard-390-before.png)、[右方向键后40px可见位移](evidence/keyboard-390-after.png)。原截图全部保留；[续验日志](evidence/keyboard-verification.txt)记录25个键盘用例及完整复制/导航重跑结果。Orca自身方向键默认动作差异仍存在，不据此声称Orca已修复；独立Chromium原生键盘访问已获得运行证据，屏幕阅读器及其他浏览器仍按剩余验收执行。

本轮继续采用 `accessibility` 指引：“Validate Sequential Navigations using keyboards alone”，实际验证Tab和方向键；保留原生滚动而不叠加定制键盘行为。

## 公开镜像路径续验

2026-12-07，基于 `067143240afbd8274b2c9cbe5c8892fdaa0bbb3c` 修正。协调者已核实公开 `helibin/xfer` main 不含 `apps/sync` 或 `sync-image` 目标，原先「克隆后构建」对公开用户不可执行；此次不推源码、不发布新镜像。

### 当前页面行为

- 默认第一步为 `docker pull --platform linux/amd64` 拉取固定1.3.1版本与digest，检查实际镜像平台，再创建工作目录；无需Git、Go或源码构建。
- `.env` 的 `REGISTRY_SYNC_IMAGE` 同步为同一公开固定引用；Compose明确声明 `platform: linux/amd64`。说明ARM主机需自行准备amd64仿真，不声称多架构或仿真已验收。
- 启动命令先执行Compose配置解析与 `docker compose run --rm --no-deps xfer-sync check`，再启动服务并检查健康。
- `make sync-image` 仅在「已拥有完整单仓源码」的折叠说明中出现，明确公开main不可用于该构建。撤掉指向公开main尚不存在的Sync部署、模块、Zot文档链接，默认Harbor部署和配置直接指向本页可用锚点；已有源码的人仍可按文件路径查阅Zot文档。
- Relay、获批完整源码安装复制字符串、旧包下载、安装器、归档及校验指针均未改动。

### 真实公开产物验证

- 未附凭据的 Registry manifest GET 首次返回401，响应是标准Bearer challenge；之后匿名调用公开token服务并取回manifest，计算SHA256与固定digest完全一致。没有使用账号登录、私有token或创建任何云资源。
- 实际运行页面中的固定镜像 `docker pull` 成功，Docker显示指定digest；`docker image inspect` 显示 `linux/amd64`，RepoDigests一致。
- 新增 [test-sync-guide.py](scripts/test-sync-guide.py)，从当前Orca页面读取 `sync-env`、`sync-config`、`sync-compose` 文本，分别保存为临时 `.env`、`config.yaml`、`compose.yaml`；配置内容仍为 `.invalid` 域名和CHANGE_ME凭据。
- 实际执行 `docker compose config --quiet` 与公开镜像 `check` 均通过，随后 `up -d --wait` 达到healthy；容器内默认healthcheck、显式 `/health/live` 与 `/health/ready` 均通过，实际运行镜像引用包含完整固定digest。
- 为隔离测试，使用唯一项目 `xfer-guide-aa6fc1860000`、独立SQLite命名卷和 `internal:true` 网络，测试override清除宿主机端口绑定。最初尝试在internal网络绑定随机回环端口未得到可用映射，故改用实际容器内healthcheck证明两端点HTTP200；不据此声称宿主机18080映射已复验。服务与配置来自页面，只覆盖网络/端口隔离；最后删除本测试项目自己的容器、网络、队列卷。
- 未发送任何Webhook、未登录或推送真实Hub/ACR/TCR，真实云镜像复制、端到端digest与外部HTTPS代理仍需授权环境验收。

### 回归与截图

```sh
python3 apps/web/scripts/test-sync-guide.py b533e386-8b20-450e-9985-c11540ece052
python3 apps/web/scripts/test-browser.py b533e386-8b20-450e-9985-c11540ece052
```

`test-browser.py` 仍核对两种尺寸共28次真实系统剪贴板及适用shell语法、导航、主题和控制台，并改用固定公开容器的无网络 `check`，不再依赖本地未发布源码编译。新增折叠说明后，测试通过精确 `#install>details>summary` 选择Relay旧包说明，避免Orca命令解析含空格选择器造成未命中。

本轮 `node --check`、`make web-build`、AISTD doctor、Python编译检查及 `git diff --check`通过；键盘25个溢出代码区回归也重新通过。未重跑与文案、示例和浏览器测试无关的Relay Go全量测试。构建JS gzip8.48KB，原预览进程持续提供 <http://localhost:4173/>。

重抓受影响区域，旧截图保留作历史证据：

- [1440px Sync说明](evidence/sync-public-desktop-overview.png)、[1440px公开镜像步骤](evidence/sync-public-desktop-pull.png)。
- [390px Sync说明](evidence/sync-public-390-overview.png)、[390px公开镜像步骤](evidence/sync-public-390-pull.png)。
- [公开产物、容器运行与浏览器回归日志](evidence/sync-public-verification.txt)。

全部变更仍仅本地提交，无push、官网部署、镜像发布或云资源写入。Orca方向键默认动作差异、屏幕阅读器及非Chromium浏览器的边界保持上一轮记录。

## 2026-12-08 双语续修与下载边界

基于 `1546f5e` 续修，仅改官网文案、语言状态和浏览器回归。当前候选的新向导仍未公开发布；当前源码安装命令从已提供候选的仓库根运行。旧公开 curl 示例固定 `0.1.0-preview.1`，并明确不含新向导。两种语言共享同一份技术命令；示例前缀、注释与 shell 输出用相同的英文占位说明。

语言切换覆盖 Relay / Sync 正文、导航、代码区名称、复制反馈、主题切换按钮、标题、描述和 `html.lang`；语言选择按钮使用目标语言并声明自身 `lang`。实现保留 localStorage 被禁用时的容错分支，缺省简体中文；本次运行时只验收正常存储下的持久性。

本地生产构建快照预览为 <http://127.0.0.1:4174/>，由保留终端 `term_ae77f41d-906f-4005-9449-96eaa26703d6` 服务，根目录 `/tmp/xfer-bilingual-preview-20261208`。原有 `apps/web/dist` 的入口与旧归档保持原样，没有部署、push 或上传新产物。

### 官方 qshell 下载的实际边界

新的独立 GET 请求目标：`https://github.com/qiniu/qshell/releases/download/v2.22.1/qshell-v2.22.1-darwin-amd64.tar.gz`。请求设置 connect timeout 10 秒、总时限 30 秒；HTTP 200，实际接收 149,297 / 8,825,784 bytes，用时 30.178745 秒，`curl` 退出 28。HTTP 200 只说明归档地址可达，这次请求没有取得完整归档，未做该请求文件的完整 SHA256 验收，不能算公开产物下载成功。

CLI 当前代码的完整下载上限是 10 分钟，与上述 30 秒网络探针不同；本次没有等满 10 分钟，也没有证明真实入口 `xfer init` 在该网络下能完成官方归档下载。固定哈希与本地替身测试不替代官方大归档下载或真实七牛权限验收。本次没有改动 qshell、SFTP 或 Sync 实现。

### 续修验证结果

- `node --check apps/web/src/main.js`、`make check`、`make build`、`make web-build`、`aistd doctor --dir .` 均退出 0；AISTD 只检查标准快照完整性。
- `python3 apps/web/scripts/test-locales.py 0dc3d072-5f02-4a5a-9a49-9d63cd65b4f2` 退出 0。在 1440×900 与 390×844 各测试中英两种语言，共 56 次复制按钮真实点击，用 macOS `pbpaste` 与显示命令逐字比对；两种语言的 14 段命令字节一致。
- 四种状态都验证标题、描述、`html.lang`、locale 刷新持久性、Relay/Sync 两条导航和首屏入口、无页面横向溢出、主题切换及随语言更新的主题标签。英文全文及可访问标签无未映射中文，目标语言选择按钮除外，该按钮显式声明自身语言。
- 复制拒绝负例通过临时令 Clipboard API 返回拒绝来验证两种语言的失败文案；真实成功复制与这个负例区分记录。每个负例后重新导航恢复真实 Clipboard API。
- Orca 在重载后偶发鼠标命中未改变语言，测试使用原生键盘 Enter 激活语言按钮并检查实际 DOM/存储；其他导航和复制按钮仍用真实鼠标点击。没有把点击回执当作语言切换或复制成功的证据。
- 浏览器控制台无条目，无截断；已查看中英文桌面与 390px 截图，两条首屏路径及 CTA 均可见。没有执行 VoiceOver 人工验收，也没有重跑旧 `test-browser.py` 的 Docker/真实云容器部分；本次新增浏览器回归聚焦官网双语行为。

完整命令与浏览器输出：[bilingual-20261208.txt](evidence/bilingual-20261208.txt)。以下是本次最终构建的实际截图：

- [zh-1440px](evidence/bilingual-20261208-zh-1440px.png)
- [en-1440px](evidence/bilingual-20261208-en-1440px.png)
- [zh-390px](evidence/bilingual-20261208-zh-390px.png)
- [en-390px](evidence/bilingual-20261208-en-390px.png)
