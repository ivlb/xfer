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
ref="${GITHUB_REF:-}"
if [[ "$module" == web || "$ref" == refs/tags/web-v* ]]; then
  web_version="$(python3 -c 'import json; print(json.load(open("apps/web/package.json"))["version"])')"
  [[ "$web_version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || { echo 'Invalid Web version in apps/web/package.json.' >&2; exit 1; }
fi
case "$ref" in
  refs/tags/web-v*)
    [[ "${ref#refs/tags/web-v}" == "$web_version" ]] || { echo 'Web tag must match apps/web/package.json.' >&2; exit 1; } ;;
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
      --build-arg "RELAY_VERSION=$relay_version" --build-arg "SYNC_VERSION=$sync_version" \
      --build-arg "VERSION=$version" -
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
    version="$web_version"
    if [[ "${CI_PROVIDER:-}" == gitea ]]; then
      case "$ref" in
        refs/heads/main|refs/tags/web-v*) ;;
        *) version="$web_version-dev.${revision:0:7}" ;;
      esac
      build_gitea_package apps/web
    else
      rm -rf -- apps/web/dist
      (
        cd apps/web
        XFER_VERSION="$relay_version" XFER_SYNC_VERSION="$sync_version" XFER_PROFILE=github sh scripts/build-site.sh
      )
      tar -czf "$output/xfer-web.tar.gz" -C apps/web/dist .
    fi
    ;;
esac

if [[ "$module" == sync || ( "$module" == web && "${CI_PROVIDER:-}" == gitea ) ]]; then
  bash scripts/ci-image.sh "$module" build
  images=("xfer-$module:ci-${revision:0:7}")
  if [[ "$module" == sync && "$ref" == refs/tags/sync-v* ]]; then
    release_image="ghcr.io/ivlb/xfer-sync:$sync_version"
    if [[ "${CI_PROVIDER:-}" == gitea ]]; then
      release_image="hub.vlb.cn/public/vlb/xfer-sync:$sync_version"
    fi
    docker tag "${images[0]}" "$release_image"
    images+=("$release_image")
  fi
  docker save "${images[@]}" | gzip > "$output/xfer-$module-linux-amd64.tar.gz"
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
