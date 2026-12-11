# Sync 默认单事件令牌与可选 HTTP 身份

接续源码 `931bb9e` 与 [三文件验收](sync-files-digest-20261211.md)，本轮只修改 `apps/web/src/main.js`、既有 `test-sync-files.py` / `test-sync-guide.py` 及本报告和证据。预览继续使用 **http://127.0.0.1:4174/#sync** 的既有 HTTP 服务；没有修改后端、安装器、四平台包或运行中的既有服务，也没有 push、deploy 或公网写入。

默认 `.env` 删除 Harbor/Zot 独立 provider 令牌；默认 `config.yaml` 删除两个 provider 的令牌覆盖引用。Harbor 默认启用，Zot 仍是可取消注释的完整 provider 示例，两者都从 source 继承 `HUB_TOKEN`。管理、metrics、独立 API client 的 env 与 YAML 引用移入已有的“可选变量与功能启用方式”，默认折叠。展开后明确说明 env 追加、字段合并到现有 HTTP 并保留 LISTEN/MAX_BODY_BYTES，不能以这两个可选片段覆盖完整文件。三个默认文件仍各自完整可复制，私有 Registry 账号、通知、健康检查与 Compose 变量覆盖保持原有说明。

## 能否把 Webhook、metrics、admin 合并成一个令牌

**当前源码不允许。** `apps/sync/internal/config/types.go:80` 的 `EventProviders` 为省略覆盖的 provider 继承 source 令牌引用；`internal/config/load.go:171` 对令牌值的 SHA256 做全局身份去重，只有相同 owner 可以共值。所有同一 source 的 provider 使用 `source/<ID>` owner（`:232`），所以 Harbor/Zot 共用 `HUB_TOKEN` 合法；metrics、admin 分别使用 `metrics` / `admin` owner（`:187`、`:192`），独立 API client 使用 `client/<ID>`（`:268`），与事件身份、彼此以及其他 source 都必须互异。换 env 名称但填同值也会拒绝。

`internal/httpapi/http.go:51` 起按 provider/source 取事件身份，`:145` 仅在 admin 或 API client 配置存在时注册任务 API，`:159` 仅在 metrics 配置存在时注册 metrics。`HTTP.API_CLIENTS` 的 `tasks:read` / `tasks:retry` 是单独权限身份；admin 关闭不会关闭它。直接允许一个密钥覆盖这些身份会改变现有鉴权边界，并需要决定轮换、权限归属与失败语义；本轮不改这些后端能力。最小事件服务只需要一个 `HUB_TOKEN`，启用其他能力后使用不同密钥。

## 本地验收与保留证据

证据目录：[evidence/sync-token-20261211](evidence/sync-token-20261211)。验收复用原脚本，输入来自实际页面复制按钮、Enter 激活与系统 `pbpaste`，没有从源码拼造默认文件。中英文 × 1440/390 检查默认折叠和展开状态、三个完整文件、两个既有 digest 块及两个可选 HTTP 片段，跨语言/视口逐字比较。`copied-blocks.json` 与 `copied/{zh,en}/` 保留实际剪贴板字节。

运行验收只使用纯测试数据、已有本地候选镜像与随机 Compose 项目。原始 Compose 先验证语法；隔离覆盖取消宿主端口、使用 internal 网络及独立命名卷，再执行候选 check、健康检查与 HTTP 验证。Harbor/Zot 事件重用项目合约 fixtures，Zot event source 改为页面配置的示例值；其仓库不匹配 `public/**`，不触发真实仓库复制。错误 token 断言 401，继承 `HUB_TOKEN` 断言 202 accepted；202 只证明本地事件接受，不证明镜像复制。

本地候选仍为 `xfer-sync:1.3.2-local.20261210.1`，image ID `sha256:c4ddc36a47507feeb4f885a49b5d91659549a000acaede212c2b31c51b77e236`，label revision `d60916f5ab776af51df40f2b8e6ce0ec4b0afa15`，见 [candidate-image.log](evidence/sync-token-20261211/candidate-image.log)。本轮不重建镜像。下表 `<page>` 是实际使用的 Orca browser page ID `206d62a7-77f0-4173-abd5-42c651ad6985`。

| 命令/检查 | 实际退出 | 证据与结果 |
| --- | --- | --- |
| `node --check apps/web/src/main.js` | 0 | [javascript-syntax.log](evidence/sync-token-20261211/javascript-syntax.log) |
| `python3 -m py_compile apps/web/scripts/test-sync-guide.py apps/web/scripts/test-sync-files.py` | 0 | [python-syntax.log](evidence/sync-token-20261211/python-syntax.log) |
| 在 `apps/web` 以 Vite `build({root:".",publicDir:false,build:{emptyOutDir:false}})` 构建 | 0 | [web-build.log](evidence/sync-token-20261211/web-build.log)；不复制 publicDir，不触碰安装器/包，也不删除已有 assets；仅将 index 与引用的 assets 复制到既有 4174 目录 |
| `aistd doctor --dir .` | 0 | [doctor.log](evidence/sync-token-20261211/doctor.log)；只证明固定标准来源一致 |
| 在实际复制的 `copied/zh` 运行 `docker compose --env-file .env -f compose.yaml config --quiet` | 0 | [compose-config.log](evidence/sync-token-20261211/compose-config.log)；原始三文件未经隔离覆盖 |
| `python3 apps/web/scripts/test-sync-guide.py <page> docs/evidence/sync-token-20261211/copied-blocks.json` | 0 | [sync-guide.log](evidence/sync-token-20261211/sync-guide.log)；候选 check、healthy、live/ready、默认关闭、可选身份、provider 继承、Registry 与通知必需字段 |
| 补齐 HTTP 探针退出码断言后，再执行同一 `test-sync-guide.py` 命令 | 0 | [sync-guide-final.log](evidence/sync-token-20261211/sync-guide-final.log)；401/404 必须退出 1，200/202 必须退出 0，全部通过 |
| 首次 `test-sync-files.py <page> docs/evidence/sync-token-20261211` | 1，已定位并修正 | [browser-check.log](evidence/sync-token-20261211/browser-check.log)；中文 1440 的七项复制通过，中文 390 的可选 YAML 没有横向溢出，旧脚本却强求滚动，造成测试假设误报；现仅对实际溢出的代码区域断言键盘滚动 |
| 恢复 `test-sync-files.py <page> docs/evidence/sync-token-20261211 zh:390` | 0 | [browser-zh-390.log](evidence/sync-token-20261211/browser-zh-390.log) |
| 同命令分别选择 `en:1440`、`en:390` | 各 0 | [browser-en-1440.log](evidence/sync-token-20261211/browser-en-1440.log)、[browser-en-390.log](evidence/sync-token-20261211/browser-en-390.log)、[browser-resume-exits.json](evidence/sync-token-20261211/browser-resume-exits.json)；四组各七项矩阵验收完成，恢复中有重复执行 |
| 比较原三文件验收中的 Compose、image-load、两个 digest 块 | 0 | [unchanged-blocks.log](evidence/sync-token-20261211/unchanged-blocks.log)；四块与 `931bb9e` 的实际页面字节相同，未重跑无改动的本地 OCI digest 测试 |
| Python 断言所有记录文件 SHA256、原容器 ID/名称/镜像显示及预览 PID，并检查临时 Compose 资源不存在 | 0 | [preserved-resources-final.log](evidence/sync-token-20261211/preserved-resources-final.log)；全部 82 个文件、36 个运行容器及 PID 62557 保留，两组临时容器/网络/卷清理完成 |
| `git diff --check` 与暂存区同项检查 | 0 | [diff-check.log](evidence/sync-token-20261211/diff-check.log) |
| `swift docs/evidence/sync-token-20261211/screenshot-raster-check.swift docs/evidence/sync-token-20261211/*.png` | 0 | [screenshot-raster-check.log](evidence/sync-token-20261211/screenshot-raster-check.log)；36 张最终矩阵截图右半幅均含正常页面像素内容，排除本轮观察到的缩到左上角捕获异常；此检查不替代人工视觉查看 |

可选 identity 验收涵盖：只加 env 仍不注册路由；合并并启用 YAML 后 metrics/admin 要正确密钥才返回 200；独立只读 client 在没有 admin 时可用。admin/event、metrics/event、admin/metrics、client/event 同值配置均断言 `check` 退出 1 且返回指定字段的 `invalid_configuration`。私有 Registry 成对账号和通知必需引用的负例也断言退出 1；401/404 HTTP 探针预期退出 1，200/202 预期退出 0，最终脚本逐项断言。

资产初次复核曾将 `docker ps` 的镜像简写与 `inspect Config.Image` 的带 digest 引用直接比较，退出 1（[preserved-resources-attempt.log](evidence/sync-token-20261211/preserved-resources-attempt.log)）；改为前后一致的 `docker ps` 三列集合比较后全部通过，没有修改或重启该服务。最终没有未解决失败。日志入库时只统一 LF 与去掉行尾空格，不修改实际复制文件或 JSON 中的配置字节。

36 张矩阵截图命名为 `{zh,en}-{1440,390}-{files-heading,sync-env,sync-config,sync-compose,sync-verify-tcr,sync-verify-acr,options,sync-http-env,sync-http-config}.png`。已查看默认文件与展开片段截图，示例：[中文默认 390](evidence/sync-token-20261211/zh-390-files-heading.png)、[中文展开 390](evidence/sync-token-20261211/zh-390-sync-http-env.png)、[英文默认 390](evidence/sync-token-20261211/en-390-files-heading.png)、[英文展开 390](evidence/sync-token-20261211/en-390-sync-http-config.png)、[英文展开 1440](evidence/sync-token-20261211/en-1440-sync-http-config.png)。[final-mobile-layout.json](evidence/sync-token-20261211/final-mobile-layout.json) 记录英文小屏实际 inner/client/scroll width 均为 390、scale 1 与展开状态；验收后恢复中文 1440 和默认折叠。

Orca 曾把五张 PNG 的页面缩到左上角，实际 DOM 与剪贴板正确。针对性重新捕获后，三张仍受影响；保持 CSS 视口不变、将捕获 DPR 设为 2 后重截并逐张查看，最终均为正常 1440×900 / 390×844 PNG，见 [capture-recovery.log](evidence/sync-token-20261211/capture-recovery.log)。保留一张明确标为 [capture-attempt](evidence/sync-token-20261211/capture-attempt/en-1440-sync-http-env.png) 的旧异常截图，像素检查器对它退出 1，外层断言该预期非零并通过（[screenshot-raster-negative.log](evidence/sync-token-20261211/screenshot-raster-negative.log)）；它不属于 36 张最终矩阵。该检查器仅用于本轮已观察到的捕获异常，不是通用视觉质量判定。

## 验收边界

没有读取真实凭据、投递真实通知、向真实 Hub/ACR/TCR 写入、验证真实云端权限/配额/网络、验证公开镜像匿名拉取或执行全量后端测试。保留原 dirty 清单、固定包/安装器 SHA256、既有容器清单；只更新本地网页 index 与带哈希 assets，不把 dist dirty 纳入提交。回退本轮提交即可还原源码与指南；预览可用原源码重新构建网页，固定包与安装器不受影响。

### Modern Web Guidance

- **`html`**：我沿用原生 details，将可选令牌片段放在 summary 后，保持默认关闭并可用 Enter 展开；可滚动代码继续使用已有命名 region 和 tabindex（“place `<summary>` as the *first* child of `<details>`”）。没有新增复制监听、依赖或后端开关。

遵守 ponytail，只调整既有指南与相关验收；未扩展产品权限或发布流程。
