# 官网首次使用体验

基线：`873852e8f68aefe820b32ce5e6305b0354f49184`。本地分支：`fix/xfer-first-use-zh`；原 `fix/xfer-install-copy` 保留。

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
