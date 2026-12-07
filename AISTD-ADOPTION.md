# Standards adoption review

## Source and lock evidence

`aistd init --dir .` was run with `aistd 0.1.0 prototype` from `/Users/macadmin/.local/bin/aistd`; `aistd doctor --dir .` passed on 2026-12-07. The lock pins engineering v1.0 archive `6cad0f6013e8ce7c925041b9d7ad8913d404e184e2828d711bf03edbaadf6cc6` and visual v1.0 archive `f18ea62a1cb552a43b31e560d03519757523dab819784748eb597bb1b8c757e5`; it records SHA-256 for every managed source file under `.aistd/standards/`.

## Applied requirements

- Existing Go module and `make check`/`make build` remain the source of truth; the standard's API template is not copied over the existing CLI.
- Existing Vite site, install script, release archive and `dist/` preview are retained; the visual standard is used as a review reference while the Xfer visual language remains its approved green terminal design.
- Public Sync and Relay documentation keeps secrets in environment/config references, uses fixed image tags, and describes runtime checks and verification boundaries.
- `.aistd/standards.lock.json` and the complete pinned source snapshots are committed for reproducible review.
- Xfer now contains `apps/relay` (root Go module and existing xfer CLI), `apps/sync` (independent registry-sync module and OCI image) and `apps/web` (website/CLI package entry). Each app has explicit Make/CI verification; Sync's source snapshot and its AISTD lock were not overlaid on the root standard.

## Exceptions and follow-up

- The engineering standard assumes a Go API and React TypeScript app, while Xfer is a Go CLI with a vanilla Vite JavaScript site; migrating templates would destroy the existing product contract, so this is an intentional applicability exception.
- AISTD `doctor` verifies snapshot integrity only. It does not establish product conformance, real Kodo access, cloud registry replication, native platform builds, or visual QA.
- Desktop/mobile browser interaction, real Kodo credentials, and third-party Registry Sync cloud delivery remain separate acceptance work; no production resource was used.
