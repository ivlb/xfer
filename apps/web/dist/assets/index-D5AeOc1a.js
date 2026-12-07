(function(){const o=document.createElement("link").relList;if(o&&o.supports&&o.supports("modulepreload"))return;for(const e of document.querySelectorAll('link[rel="modulepreload"]'))d(e);new MutationObserver(e=>{for(const s of e)if(s.type==="childList")for(const l of s.addedNodes)l.tagName==="LINK"&&l.rel==="modulepreload"&&d(l)}).observe(document,{childList:!0,subtree:!0});function u(e){const s={};return e.integrity&&(s.integrity=e.integrity),e.referrerPolicy&&(s.referrerPolicy=e.referrerPolicy),e.crossOrigin==="use-credentials"?s.credentials="include":e.crossOrigin==="anonymous"?s.credentials="omit":s.credentials="same-origin",s}function d(e){if(e.ep)return;e.ep=!0;const s=u(e);fetch(e.href,s)}})();const m=document.querySelector("#app"),r="https://github.com/helibin/xfer";m.innerHTML=`
  <header class="site-header" data-header>
    <a class="brand" href="#top" aria-label="Xfer home">
      <span class="brand-mark">↗</span>
      <span>Xfer</span>
    </a>
    <nav class="desktop-nav" aria-label="Primary navigation">
      <a href="#workflows">Workflows</a>
      <a href="#how-it-works">How it works</a>
      <a href="#docs">Docs</a>
    </nav>
    <div class="header-actions">
      <button class="icon-button" type="button" data-theme-toggle aria-label="Switch color theme" title="Switch color theme">◐</button>
      <a class="text-link" href="${r}" target="_blank" rel="noreferrer">GitHub <span aria-hidden="true">↗</span></a>
      <button class="menu-button" type="button" data-menu-toggle aria-expanded="false" aria-controls="mobile-menu" aria-label="Open menu">Menu</button>
    </div>
    <div id="mobile-menu" class="mobile-menu" data-mobile-menu>
      <a href="#workflows">Workflows</a>
      <a href="#how-it-works">How it works</a>
      <a href="#docs">Docs</a>
      <a href="${r}" target="_blank" rel="noreferrer">GitHub ↗</a>
    </div>
  </header>

  <main id="top">
    <section class="hero" aria-labelledby="hero-title">
      <div class="hero-grid"></div>
      <div class="hero-glow"></div>
      <div class="hero-copy reveal">
        <p class="eyebrow"><span class="status-dot"></span> CLI-first transfer utility</p>
        <h1 id="hero-title">Move what<br /><em>matters.</em></h1>
        <p class="hero-lede">Xfer moves files, directories, and Docker images across networks using storage you control.</p>
        <div class="hero-actions">
          <a class="button button-primary" href="#install">Install from source <span aria-hidden="true">↗</span></a>
          <a class="button button-quiet" href="#workflows">See the workflows <span aria-hidden="true">↓</span></a>
        </div>
      </div>
      <div class="hero-terminal reveal reveal-delay" aria-label="Xfer terminal example">
        <div class="terminal-topline"><span class="terminal-dot red"></span><span class="terminal-dot yellow"></span><span class="terminal-dot green"></span><span class="terminal-path">xfer / transfer</span><span class="terminal-live">LIVE</span></div>
        <div class="terminal-body">
          <p><span class="prompt">$</span> xfer upload ./release --key build/latest</p>
          <p class="terminal-muted">preparing artifact <span class="terminal-bar"><i></i></span> 100%</p>
          <p class="terminal-success">✓ uploaded · sha256: 9f8c...a42d</p>
          <p><span class="prompt">$</span> xfer download build/latest -o ./release</p>
          <p class="terminal-muted">verified · 248 MB · 00:14</p>
        </div>
      </div>
      <div class="hero-foot"><span>Files · directories · images</span><span>Built for the awkward network</span></div>
    </section>

    <section class="manifesto section-pad reveal" id="how-it-works">
      <div class="section-label">01 / The idea</div>
      <div class="manifesto-content">
        <h2>A small tool for the space <span>between machines.</span></h2>
        <p>When two networks cannot meet, Xfer gives the transfer a deliberate middle step. No account. No central service. Just a CLI and your storage.</p>
      </div>
    </section>

    <section class="workflows section-pad" id="workflows">
      <div class="section-heading reveal">
        <div class="section-label">02 / Workflows</div>
        <h2>Three commands.<br /><span>One clear path.</span></h2>
      </div>
      <div class="product-entries" aria-label="Xfer products">
        <a class="product-entry" href="#sync"><span class="product-kicker">Xfer Sync</span><strong>Hub in, mirrors out.</strong><span>Receive OCI events at a self-hosted hub and distribute matching tags to third-party registries.</span><b aria-hidden="true">↗</b></a>
        <a class="product-entry" href="#relay"><span class="product-kicker">Xfer Relay</span><strong>Across the awkward network.</strong><span>Upload from a reachable machine to Kodo, then download and verify on the other side.</span><b aria-hidden="true">↗</b></a>
      </div>
      <div class="workflow-list">
        <article class="workflow-row reveal">
          <div class="workflow-number">01</div>
          <div class="workflow-info"><h3>Upload</h3><p>Put a file, directory, or image into your relay storage.</p></div>
          <div class="workflow-command"><code>xfer upload ./release</code><button class="copy-button" type="button" data-copy="xfer upload ./release" aria-label="Copy upload command">Copy</button></div>
        </article>
        <article class="workflow-row reveal reveal-delay">
          <div class="workflow-number">02</div>
          <div class="workflow-info"><h3>Download</h3><p>Fetch it on the other side, verify it, and keep moving.</p></div>
          <div class="workflow-command"><code>xfer download build/latest -o ./release</code><button class="copy-button" type="button" data-copy="xfer download build/latest -o ./release" aria-label="Copy download command">Copy</button></div>
        </article>
        <article class="workflow-row reveal reveal-delay-2">
          <div class="workflow-number">03</div>
          <div class="workflow-info"><h3>Harbor</h3><p>Move a trusted image package into the registry your team uses.</p></div>
          <div class="workflow-command"><code>xfer harbor nginx:alpine</code><button class="copy-button" type="button" data-copy="xfer harbor nginx:alpine" aria-label="Copy Harbor command">Copy</button></div>
        </article>
      </div>
    </section>

    <section class="relay-section section-pad reveal" id="relay">
      <div class="section-label">03 / A useful middle</div>
      <div class="relay-layout">
        <div class="relay-copy"><h2>Your network.<br /><span>Your storage.</span></h2><p>Xfer does not become another service to operate. Configure a Kodo relay, run the command where the source is reachable, then collect the verified result where it belongs.</p><pre class="relay-code"><code># relay machine
xfer init
xfer upload ./release relay/2026-12-07/release

# destination machine
xfer init
xfer download prefix relay/2026-12-07/release ./release</code></pre><a class="arrow-link" href="#docs">Read the model <span aria-hidden="true">↗</span></a></div>
        <div class="relay-diagram" aria-label="Source to relay to destination diagram">
          <div class="diagram-line"></div>
          <div class="diagram-node node-source"><span>01</span><strong>Source</strong><small>reachable here</small></div>
          <div class="diagram-node node-relay"><span>02</span><strong>Relay</strong><small>your Kodo space</small></div>
          <div class="diagram-node node-destination"><span>03</span><strong>Destination</strong><small>verified here</small></div>
        </div>
      </div>
    </section>

    <section class="install-section section-pad" id="install">
      <div class="install-panel reveal">
        <div class="section-label">04 / Get started</div>
        <div class="install-layout">
          <div><h2>Start local.<br /><span>Stay in control.</span></h2><p>Build the CLI, choose your relay, and keep your credentials where they already live.</p></div>
          <div class="install-code"><div class="code-line"><span>$</span> git clone https://github.com/helibin/xfer.git</div><div class="code-line"><span>$</span> cd xfer &amp;&amp; make install</div><div class="code-line"><span>$</span> export PATH="$HOME/.local/bin:$PATH"</div><div class="code-line"><span>$</span> xfer init</div><div class="code-line code-comment"># choose Kodo, then configure your relay</div><button class="copy-button light" type="button" data-copy="git clone https://github.com/helibin/xfer.git && cd xfer && make install && export PATH="$HOME/.local/bin:$PATH" && xfer init" aria-label="Copy source install commands">Copy commands</button></div>
        </div>
      </div>
    </section>

    <section class="sync-section section-pad reveal" id="sync">
      <div class="section-label">04 / Xfer Sync</div>
      <div class="sync-layout"><div><h2>One hub.<br /><span>Every mirror.</span></h2><p>Build Xfer Sync from apps/sync and run its Registry Sync container beside your registry. A matching OCI tag event is accepted once, then routed to the configured targets.</p><a class="arrow-link" href="#sync-guide">Read the deployment notes <span aria-hidden="true">↗</span></a></div><div id="sync-guide"><pre class="sync-code"><code># build locally from the repository root
make sync-image

# .env
REGISTRY_SYNC_IMAGE=registry-sync:1.3.1-xfer-local
METRICS_TOKEN=metrics-example
ADMIN_TOKEN=admin-example
HUB_TOKEN=webhook-example
HUB_USERNAME=hub-user
HUB_PASSWORD=hub-password
MIRROR_USERNAME=mirror-user
MIRROR_PASSWORD=mirror-password

Save the block above as .env (one assignment per line). Save the next block as config.yaml.

# config.yaml
CONFIG_VERSION: 1
HTTP: {LISTEN: ":8080", METRICS_TOKEN_ENV: METRICS_TOKEN, ADMIN_TOKEN_ENV: ADMIN_TOKEN, MAX_BODY_BYTES: 1048576}
STORAGE: {PATH: /var/lib/registry-sync/queue.db}
WORKERS: {SYNC: 1, NOTIFY: 1, TASK_TIMEOUT: 30m, MAX_ATTEMPTS: 3, RETRY_BASE: 5s, RETRY_MAX: 1m}
RECONCILE: {ENABLED: false, INTERVAL: 10m}
SOURCES:
  - ID: hub
    REGISTRY: hub.example.com
    USERNAME_ENV: HUB_USERNAME
    PASSWORD_ENV: HUB_PASSWORD
    WEBHOOK_TOKEN_ENV: HUB_TOKEN
    PROVIDERS: [{TYPE: zot, EVENT_SOURCE: https://hub.example.com, EVENT_TYPE_PREFIX: zotregistry}]
TARGETS: [{ID: mirror, REGISTRY: registry.example.com, USERNAME_ENV: MIRROR_USERNAME, PASSWORD_ENV: MIRROR_PASSWORD}]
POLICIES: [{ID: public-images, ENABLED: true, SOURCE: hub, REPOSITORIES: ["public/**"], TAGS_INCLUDE: ["*"], DESTINATIONS: [{TARGET: mirror, STRIP_PREFIX: "public/", PREFIX: "public/"}]}]

Save the block above as config.yaml. Save the next block as compose.yaml.

# compose.yaml
services:
  sync:
    image: \${REGISTRY_SYNC_IMAGE}
    user: "65532:65532"
    env_file: .env
    environment: {REGISTRY_SYNC_CONFIG: /etc/registry-sync/config.yaml}
    volumes: [./config.yaml:/etc/registry-sync/config.yaml:ro, queue:/var/lib/registry-sync]
    ports: ["127.0.0.1:8080:8080"]
    read_only: true
    tmpfs: ["/tmp:mode=1777,size=32m"]
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    command: [serve]
volumes: {queue: {}}</code></pre><p class="sync-note">Run <code>docker compose up -d</code>, then check <code>/health/live</code> and <code>/health/ready</code>. Configure the Hub webhook at <code>/v1/events/zot/hub</code>; expose it through your HTTPS proxy so the Hub can reach it. Relay uses one Kodo bucket and prefix on both machines: the relay uploads with <code>xfer upload ./release relay/…</code>, and the destination downloads that same prefix with <code>xfer download prefix relay/… ./release</code>.</p></div></div>
    </section>

    <section class="docs-section section-pad reveal" id="docs">
      <div class="docs-copy"><div class="section-label">06 / Read next</div><h2>Useful docs,<br /><span>no ceremony.</span></h2></div>
      <div class="docs-links"><a href="${r}/blob/main/README.md" target="_blank" rel="noreferrer"><span>Quick start</span><small>Install, configure, and run your first transfer</small><b>↗</b></a><a href="${r}/blob/main/docs/development.md" target="_blank" rel="noreferrer"><span>Development</span><small>Monorepo layout, Make targets, and checks</small><b>↗</b></a><a href="${r}/blob/main/docs/xfer-kodo-test.md" target="_blank" rel="noreferrer"><span>Kodo acceptance</span><small>Run the two-machine relay test safely</small><b>↗</b></a></div>
    </section>
  </main>

  <footer class="site-footer"><a class="brand" href="#top"><span class="brand-mark">↗</span><span>Xfer</span></a><span>Move what matters.</span><span>CLI-first · self-hosted · open</span></footer>
  <div class="toast" data-toast role="status" aria-live="polite"></div>
`;const t=document.querySelector("[data-toast]");let n;document.querySelectorAll("[data-copy]").forEach(a=>{a.addEventListener("click",async()=>{const o=a.dataset.copy;try{await navigator.clipboard.writeText(o),a.textContent="Copied",t.textContent="Command copied to clipboard",t.classList.add("is-visible"),clearTimeout(n),n=setTimeout(()=>t.classList.remove("is-visible"),2200),setTimeout(()=>{a.textContent="Copy"},1800)}catch{t.textContent=o,t.classList.add("is-visible"),clearTimeout(n),n=setTimeout(()=>t.classList.remove("is-visible"),3200)}})});const i=document.querySelector("[data-menu-toggle]"),c=document.querySelector("[data-mobile-menu]");i.addEventListener("click",()=>{const a=c.classList.toggle("is-open");i.setAttribute("aria-expanded",String(a)),i.textContent=a?"Close":"Menu"});c.querySelectorAll("a").forEach(a=>a.addEventListener("click",()=>{c.classList.remove("is-open"),i.setAttribute("aria-expanded","false"),i.textContent="Menu"}));document.querySelector("[data-theme-toggle]").addEventListener("click",()=>{document.documentElement.classList.toggle("light-mode")});const p=new IntersectionObserver(a=>{a.forEach(o=>{o.isIntersecting&&(o.target.classList.add("is-visible"),p.unobserve(o.target))})},{threshold:.12});document.querySelectorAll(".reveal").forEach(a=>p.observe(a));
