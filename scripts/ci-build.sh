#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
module="${1:?Expected relay, sync or web.}"
case "$module" in relay|sync|web) ;; *) echo 'Unknown build module.' >&2; exit 2 ;; esac
revision="$(git rev-parse HEAD)"
[[ "${GITHUB_SHA:-$revision}" == "$revision" ]] || { echo 'Checkout does not match the requested revision.' >&2; exit 1; }
export GITHUB_SHA="$revision"
relay_version="$(cat VERSION)"
sync_version="$(cat apps/sync/VERSION)"
case "${GITHUB_REF:-}" in
  refs/tags/sync-v*)
    [[ "${GITHUB_REF#refs/tags/sync-v}" == "$sync_version" ]] || { echo 'Sync tag must match apps/sync/VERSION.' >&2; exit 1; } ;;
  refs/tags/relay-v*)
    [[ "${GITHUB_REF#refs/tags/relay-v}" == "$relay_version" ]] || { echo 'Relay tag must match VERSION.' >&2; exit 1; } ;;
  refs/tags/v*)
    [[ "${GITHUB_REF#refs/tags/v}" == "$relay_version" ]] || { echo 'Relay tag must match VERSION.' >&2; exit 1; } ;;
  refs/tags/*) echo 'Unsupported release tag.' >&2; exit 1 ;;
esac

output="$root/dist/ci/$module"
rm -rf -- "$output"
mkdir -p "$output"

# Stream committed sources to BuildKit even when the daemon runs outside the runner.
build_gitea_package() {
  git archive "$revision" scripts/ci-pack.Dockerfile "$@" |
    docker buildx build --builder default --platform linux/amd64 --target "$module" \
      --file scripts/ci-pack.Dockerfile --output "type=local,dest=$output" \
      --build-arg "GO_IMAGE=${SYNC_BUILD_IMAGE:?}" --build-arg "NODE_IMAGE=${WEB_BUILD_IMAGE:?}" \
      --build-arg "GOPROXY=${GOPROXY:?}" --build-arg "REVISION=$revision" \
      --build-arg "RELAY_VERSION=$relay_version" --build-arg "VERSION=$version" -
}

case "$module" in
  relay)
    version="$relay_version-dev.${revision:0:7}"
    case "${GITHUB_REF:-}" in refs/tags/v*|refs/tags/relay-v*) version="$relay_version" ;; esac
    if [[ "${CI_PROVIDER:-}" == gitea ]]; then
      build_gitea_package go.mod go.sum apps/relay apps/web/scripts/package-release.sh
    else
      VERSION="$version" PLATFORMS='darwin/amd64 darwin/arm64 linux/amd64 linux/arm64' \
        XFER_RELEASE_DIR="$output/packages" sh apps/web/scripts/package-release.sh
      # The packaging entrypoint also emits latest for local use. CI keeps only the fixed set.
      mv "$output/packages/$version/"* "$output/"
      rm -rf -- "$output/packages"
    fi
    ;;
  sync)
    version="$sync_version-dev.${revision:0:7}"
    case "${GITHUB_REF:-}" in refs/tags/sync-v*) version="$sync_version" ;; esac
    ;;
  web)
    if [[ "${CI_PROVIDER:-}" == gitea ]]; then
      version="$(jq -er '.version' apps/web/package.json)-dev.${revision:0:7}"
      build_gitea_package apps/web
    else
      version="$(node -p "require('./apps/web/package.json').version")"
      # Build directly to avoid Makefile's optional copy of local dist/releases/latest.
      rm -rf -- apps/web/dist
      (
        cd apps/web
        VITE_XFER_RELEASE_BASE_URL=/releases VITE_XFER_VERSION="$relay_version" npm run build
        XFER_VERSION="$relay_version" sh scripts/render-install.sh
      )
      tar -czf "$output/xfer-web.tar.gz" -C apps/web/dist .
    fi
    ;;
esac

if [[ "$module" == sync || ( "$module" == web && "${CI_PROVIDER:-}" == gitea ) ]]; then
  bash scripts/ci-image.sh "$module" build
  docker save "xfer-$module:ci-${revision:0:7}" | gzip > "$output/xfer-$module-linux-amd64.tar.gz"
fi

python3 - "$output" "$module" "$version" "$revision" <<'PY'
import datetime
import hashlib
import json
import pathlib
import sys

output, module, version, revision = sys.argv[1:]
directory = pathlib.Path(output)
metadata = {
    "module": module,
    "version": version,
    "revision": revision,
    "builtAt": datetime.datetime.now(datetime.timezone.utc).isoformat(),
}
(directory / "source.json").write_text(json.dumps(metadata, indent=2) + "\n")
entries = []
for path in sorted(directory.iterdir()):
    if path.is_file():
        checksum = hashlib.sha256()
        with path.open("rb") as source:
            for chunk in iter(lambda: source.read(1024 * 1024), b""):
                checksum.update(chunk)
        digest = checksum.hexdigest()
        entries.append(f"{digest}  {path.name}\n")
(directory / "SHA256SUMS").write_text("".join(entries))
print(json.dumps(metadata))
PY
printf 'Built %s artifacts in %s\n' "$module" "$output"
