// Run against the GitHub preview, the default Gitea container and the same image with overrides.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright')
const [github, gitea, overridden] = process.argv.slice(2)
assert(github && gitea && overridden, 'Provide three local preview URLs')
const webVersion = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8')).version
const cases = [
  [github, 'https://xfer.vlb.cn', 'https://github.com/ivlb/xfer', 'blob/main',
    'https://github.com/ivlb/xfer/releases/download', 'relay-v1.0.1', '3.0.0', 'ghcr.io/ivlb/xfer-sync:3.0.0'],
  [gitea, 'https://xfer.helibin.com', 'https://git.vlb.cn/hlb/xfer', 'src/branch/main',
    'https://git.vlb.cn/hlb/xfer/releases/download', 'relay-v1.0.1', '3.0.0', 'hub.vlb.cn/public/vlb/xfer-sync:3.0.0'],
  [overridden, 'https://web.example.test', 'https://git.example.test/team/xfer', 'src/branch/main',
    'https://download.example.test/xfer', 'v0.4.0', '3.1.0', 'registry.example.test/team/sync:3.1.0'],
]

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_EXECUTABLE })
try {
  console.log(`Chromium ${browser.version()}`)
  for (const [origin, site, repo, tree, release, relayTag, syncVersion, image] of cases) {
    const installer = await fetch(new URL('/install.sh', origin))
    assert.equal(installer.status, 200)
    const shell = await installer.text()
    assert(shell.includes(`DEFAULT_RELEASE_BASE_URL="${release}"\n`))
    assert(shell.includes(`DEFAULT_RELEASE_TAG="${relayTag}"\n`))
    assert(shell.includes(`DEFAULT_VERSION="${relayTag.slice(relayTag.lastIndexOf('v') + 1)}"\n`))
    assert.equal((await (await fetch(new URL('/site-config.json', origin))).json()).webVersion, webVersion)

    for (const width of [1440, 390]) {
      const context = await browser.newContext({
        viewport: { width, height: width === 390 ? 844 : 900 },
        isMobile: width === 390, hasTouch: width === 390,
        permissions: ['clipboard-read', 'clipboard-write'], reducedMotion: 'reduce',
      })
      const page = await context.newPage()
      const errors = []
      page.on('pageerror', error => errors.push(error.message))
      page.on('console', message => { if (message.type() === 'error') errors.push(message.text()) })
      await page.goto(new URL('/#install', origin).href)
      await page.locator('#source-install').waitFor()
      await page.waitForFunction(() => {
        const top = document.getElementById('install').getBoundingClientRect().top
        return window.scrollY > 0 && top >= 0 && top < window.innerHeight
      })
      assert.deepEqual(await page.locator('#install .downloads a').evaluateAll(links => links.map(a => a.href)),
        ['darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64'].flatMap(platform => {
          const archive = `${release}/${relayTag}/xfer-${platform}.tar.gz`
          return [archive, `${archive}.sha256`]
        }))
      assert.deepEqual(await page.locator('#sync-local .downloads a').evaluateAll(links => links.map(a => a.href)),
        ['xfer-sync-linux-amd64.tar.gz', 'SHA256SUMS'].map(asset => `${release}/sync-v${syncVersion}/${asset}`))
      assert.equal(await page.locator('#docs .docs-links a').first().getAttribute('href'), `${repo}/${tree}/README.md`)
      assert.equal(await page.locator('footer a').last().getAttribute('href'), repo)
      assert.equal(await page.locator('.site-version code').textContent(), webVersion)
      const expected = {
        'source-install': `curl -fsSL ${site}/install.sh | sh`,
        'source-uninstall': `curl -fsSL ${site}/install.sh | sh -s -- --uninstall`,
        'sync-build': `docker pull ${image} &&\n  docker image inspect ${image} --format '{{.Os}}/{{.Architecture}}' &&\n  mkdir -p xfer-sync && cd xfer-sync`,
        'sync-env': await page.locator('#sync-env').textContent(),
      }
      assert(expected['sync-env'].startsWith(`XFER_SYNC_IMAGE=${image}\nHUB_TOKEN=`))
      for (const lang of ['zh-CN', 'en']) {
        assert.equal(await page.locator('html').getAttribute('lang'), lang)
        assert.deepEqual(await page.locator('#install .snippet-heading > span:first-child').allTextContents(),
          lang === 'en' ? ['Install or upgrade', 'Uninstall'] : ['安装或升级', '卸载'])
        assert((await page.locator('#install p.note').allTextContents()).some(text =>
          text.includes(lang === 'en' ? 'keeps configuration and data' : '保留配置和数据')))
        assert.equal(await page.locator('footer a').last().textContent(), lang === 'en' ? 'Source code ↗' : '项目源码 ↗')
        assert.equal((await page.locator('.site-version > span').textContent()).trim(), lang === 'en' ? 'Site version:' : '站点版本：')
        const summary = page.locator('#sync-local summary')
        await summary.focus()
        await page.keyboard.press('Enter')
        assert.equal(await page.locator('#sync-local').getAttribute('open'), null)
        await page.keyboard.press('Enter')
        assert.equal(await page.locator('#sync-local').getAttribute('open'), '')
        for (const [id, text] of Object.entries(expected)) {
          const button = page.locator(`button[commandfor="${id}"]`)
          await page.evaluate(() => navigator.clipboard.writeText('clipboard sentinel'))
          await button.click()
          await page.waitForFunction(async value => (await navigator.clipboard.readText()) === value, text)
          const region = page.locator(`pre:has(#${id})`)
          assert(await region.getAttribute('aria-label'))
          await page.keyboard.press('Tab')
          assert(await region.evaluate(node => node === document.activeElement))
          if (await region.evaluate(node => node.scrollWidth > node.clientWidth)) {
            await page.keyboard.press('ArrowRight')
            await page.waitForFunction(id => document.getElementById(id).parentElement.scrollLeft > 0, id)
            await page.keyboard.press('ArrowLeft')
          }
        }
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        const clipped = await page.locator('.downloads a').evaluateAll(links => links.some(link => {
          const rect = link.getBoundingClientRect()
          return rect.width === 0 || rect.left < 0 || rect.right > innerWidth
        }))
        assert(!clipped, 'A download link extends beyond the viewport')
        if (lang === 'zh-CN') await page.locator('.locale-toggle').click()
      }
      assert.deepEqual(errors, [])
      console.log(`${site} ${width}px: links, zh/en clipboard, keyboard and layout verified`)
      await context.close()
    }
  }

  const page = await browser.newPage({ locale: 'en-US' })
  await page.route('**/site-config.json', route => route.fulfill({ status: 404 }))
  await page.goto(github)
  await page.getByRole('alert').waitFor()
  assert.match(await page.getByRole('alert').textContent(), /Could not load the site configuration/)
} finally {
  await browser.close()
}
