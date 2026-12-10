# Sync 中英文公开镜像入口补齐

基线 `7f6598ccb0b94a76e3dd0a5bcf73c97fef16fa9a`；仅修改官网 `apps/web/src/main.js` 的中英文文案，保留原复制组件。本报告与源文件、证据一并提交，提交 SHA 可用 `git log -1 --format=%H -- docs/sync-public-copy-20261210.md` 获取。

当前预览仍为 **http://127.0.0.1:4174/#sync**。入口分为“已发布镜像”和“当前本地预览”，公开命令显示并复制为：

```sh
VERSION=REPLACE_WITH_PUBLISHED_VERSION
docker pull "hub.vlb.cn/public/xfer-sync:${VERSION}"
```

正文要求将 VERSION 占位值替换成发布方确认的版本，并明确新名称标签的匿名可拉取性尚未证实，配置需查对应版本文档。占位使用普通字符和带引号变量，无尖括号标签或 Shell 重定向。旧 `registry-sync:1.3.1` 仍单独链接到其完整鉴权配置，没有称为新名称下的已发布版本。

本地路径继续使用原样的固定归档下载、SHA256 校验、`docker load` 与镜像架构检查，以及后续 `.env`、config、Compose 和所有其他 Sync 代码块；浏览器逐项与修改前文本比对一致。没有重新构建镜像、归档或后端。

验证证据在 [evidence/sync-public-copy-20261210/](evidence/sync-public-copy-20261210/)：

| 检查 | 结果 |
| --- | --- |
| `node --check apps/web/src/main.js`、`git diff --check` | 退出 0 |
| `npm --prefix apps/web run build -- --emptyOutDir false` | 退出 0；新入口 `index-F3LAlawG.js`，仅向运行中的预览复制入口 HTML 及其引用的 JS/CSS，没有清空目录或复制固定包 |
| `python3 docs/evidence/sync-public-copy-20261210/browser-check.py 5d65eda9-44d1-4fa9-a952-2606d2093560` | 退出 0；Orca 真实浏览器，中英文 1440×900 / 390×844 四组合、两路径及占位文本、8 次真实点击与系统剪贴板比对、移动端横向滚动、无整页溢出、无控制台错误 |
| 公开命令 Shell 解析 | Docker stub 收到 `pull` 和完整占位镜像参数，无重定向生成文件；没有调用真实公开 pull |
| 本地归档 HTTP 下载与 SHA256 | `b1561965666a4a4f9074f19828eaa26b4698aae98a221cc2132064dbf34c4453`，与 HTTP 校验文件一致；未重跑既有容器验收 |
| 构建前后 SHA256 | `preservation.json`：131 份原有 assets、各级 releases 文件不变，包含 `.3` 与 Sync 固定归档；dirty 生成资源保留且未提交 |

10 张截图包括 `public-{zh,en}-{1440,390}.png`、`local-{zh,en}-{1440,390}.png` 和两张 `public-right-*-390.png`。已打开检查四张双路径截图及中文移动端右侧截图，正文与占位可见，小屏命令通过代码区横向滚动查看完整内容。最终日志为 `browser-check.log`，修改前代码块为 `blocks-before.json`。

前两次浏览器尝试的失败日志保留为 `browser-check-attempt.log` 和 `browser-check-scroll-attempt.log`。页面平滑滚动尚在进行时，自动化点击未命中按钮；脚本改为先即时滚动到按钮，并在每次真实复制前写入剪贴板哨兵、等待复制反馈，最终八次内容均精确匹配。没有为测试修改页面行为。

本轮不证明公开标签可拉取，没有公网发布、push、部署、权限调整或真实云仓库验收，也没有运行无关后端测试。既有本地候选运行证据仍见 [本地交付记录](first-use-delivery-20261210-local2.md) 与 [当前 .3 修复记录](sftp-recovery-fix-20261210.md)。回退此文案可反向应用本次源文件差异；预览可把入口改回保留的 `index-RW2GXW6n.js`，无需触及安装器、固定归档或其他资源。

### Modern Web Guidance

- **`html`**：我复用原有转义和代码块组件，新命令继续使用 `<pre><code>`、可聚焦 region 与可访问名称，遵循 “DO wrap `<code>` inside a `<pre>` element” 和 “DO ensure that scrollable code blocks are accessible by adding `role="region"`”；避免占位被解释成 HTML，并保留键盘查看完整命令的能力。
