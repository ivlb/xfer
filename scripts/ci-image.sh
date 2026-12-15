#!/usr/bin/env bash
set +x
set -euo pipefail

fail() { printf '%s\n' "$1" >&2; exit 1; }
summary() { printf '%s\n' "$1" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"; }
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
module="${1:?sync|web}"
case "$module" in
  sync)
    version="$(cat "$root/apps/sync/VERSION")"
    entrypoint='["/xfer-sync"]'
    ;;
  web)
    [[ "${CI_PROVIDER:-}" == gitea ]] || fail 'Web image publication requires Gitea.'
    version="$(jq -er '.version' "$root/apps/web/package.json")"
    entrypoint='["/bin/sh","/entrypoint.sh"]'
    ;;
  *) fail 'Expected sync or web.' ;;
esac
[[ "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail 'Invalid module version.'
[[ "${GITHUB_SHA:-}" =~ ^[a-f0-9]{40}$ ]] || fail 'Expected the full source revision.'
mode="${2:?build|publish}"
[[ "$mode" == build || "$mode" == publish ]] || fail 'Expected build or publish mode.'
image_version="$version-dev.${GITHUB_SHA:0:7}"
tag="dev-${GITHUB_SHA:0:7}"
promote_latest=false
case "$module:${CI_PROVIDER:-}:${GITHUB_REF:-}" in
  sync:*:refs/tags/sync-v*)
    tag="${GITHUB_REF#refs/tags/}"
    tag="${tag#sync-}"
    [[ "$tag" == "v$version" ]] || fail 'Version tag must match apps/sync/VERSION.'
    tag="$version"
    image_version="$version"
    promote_latest=true
    ;;
  web:gitea:refs/heads/main)
    tag="main-${GITHUB_SHA:0:7}"
    image_version="$version"
    promote_latest=true
    ;;
  web:gitea:refs/tags/web-v*)
    [[ "${GITHUB_REF#refs/tags/web-v}" == "$version" ]] || fail 'Web tag must match apps/web/package.json.'
    tag="$version"
    image_version="$version"
    ;;
  *:gitea:refs/heads/dev|sync:github:refs/heads/main) ;;
  *)
    if [[ "$mode" == publish ]]; then
      if [[ "$module" == web ]]; then
        fail 'Web publication requires Gitea dev, main or a web-v version tag.'
      fi
      fail 'Publication requires Gitea dev, GitHub main or a sync-v version tag.'
    fi
    ;;
esac

umask 077
work="$(mktemp -d)"
builder=''
cleanup() {
  if [[ -n "$builder" ]]; then
    docker buildx rm "$builder" > /dev/null 2>&1 || true
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export DOCKER_CONFIG="$work/auth"
mkdir -m 700 "$DOCKER_CONFIG"
command -v docker > /dev/null || fail 'Docker is required.'
command -v jq > /dev/null || fail 'jq is required.'
source_url="${GITHUB_SERVER_URL:?}/${GITHUB_REPOSITORY:?}"

build_image() {
  local context="$root/apps/sync"
  local -a build_options
  if [[ "$module" == web ]]; then
    [[ -s "$root/dist/ci/web/xfer-web.tar.gz" ]] || fail 'Web static archive is missing.'
    context="$work/web-context"
    mkdir "$context"
    cp "$root/dist/ci/web/xfer-web.tar.gz" "$context/"
    install -m 0644 "$root/apps/web/scripts/entrypoint.sh" "$context/entrypoint.sh"
    build_options=(--builder default --build-arg "RUNTIME_IMAGE=${WEB_RUNTIME_IMAGE:?Set the Web runtime image.}")
  elif [[ "${CI_PROVIDER:-}" == gitea ]]; then
    build_options=(--builder default --build-arg "BUILD_IMAGE=${SYNC_BUILD_IMAGE:?Set the Gitea Sync build image.}"
      --build-arg "GOPROXY=${GOPROXY:-https://goproxy.cn}")
  else
    builder="xfer-sync-$(basename "$work")"
    docker buildx create --name "$builder" --driver docker-container > /dev/null
    build_options=(--builder "$builder")
  fi
  docker buildx build "${build_options[@]}" "$1" --platform linux/amd64 --provenance=false \
    --file "$root/apps/$module/Dockerfile" \
    --build-arg "VERSION=$image_version" --build-arg "REVISION=$GITHUB_SHA" \
    --label "org.opencontainers.image.source=$source_url" \
    --label "org.opencontainers.image.revision=$GITHUB_SHA" \
    --label "org.opencontainers.image.version=$image_version" \
    --tag "$2" "$context"
}

verify_local() {
  docker image inspect "$1" > "$work/image.json"
  if [[ "$module" == sync ]]; then
    python3 "$root/.github/scripts/verify-sync.py" "$work/image.json" "$GITHUB_SHA" "$image_version"
  fi
  jq -e --arg source "$source_url" --arg revision "$GITHUB_SHA" --arg version "$image_version" --argjson entry "$entrypoint" '
    .[0] | .Os == "linux" and .Architecture == "amd64" and .Config.User == "65532:65532" and
    .Config.Entrypoint == $entry and .Config.Labels."org.opencontainers.image.source" == $source and
    .Config.Labels."org.opencontainers.image.revision" == $revision and .Config.Labels."org.opencontainers.image.version" == $version
  ' "$work/image.json" > /dev/null || fail 'Candidate image identity mismatch.'
}

if [[ "$mode" == build ]]; then
  local_image="xfer-$module:ci-${GITHUB_SHA:0:7}"
  build_image --load "$local_image"
  verify_local "$local_image"
  summary "Built linux/amd64 xfer-$module $image_version from $GITHUB_SHA."
  exit 0
fi

case "${CI_PROVIDER:?}" in
  github)
    [[ "${GITHUB_REPOSITORY,,}" == ivlb/xfer ]] || fail 'Expected GitHub repository ivlb/xfer.'
    registry=ghcr.io
    repository=ghcr.io/ivlb/xfer-sync
    username="${GITHUB_ACTOR:?}"
    token="${GHCR_TOKEN:?}"
    ;;
  gitea)
    [[ "${GITHUB_REPOSITORY,,}" == hlb/xfer ]] || fail 'Expected the configured Gitea repository hlb/xfer.'
    registry="${HUB_HOST:?Set the HUB_HOST Actions variable.}"
    [[ "$registry" =~ ^[A-Za-z0-9][A-Za-z0-9.-]*(:[0-9]{1,5})?$ ]] || fail 'HUB_HOST must be a registry hostname with optional port.'
    repository="$registry/public/vlb/xfer-$module"
    username="${HUB_USER:?Set the HUB_USER Actions variable.}"
    token="${HUB_PASSWD:?Set the HUB_PASSWD Actions secret.}"
    ;;
  *) fail 'Expected github or gitea CI provider.' ;;
esac
if ! printf '%s' "$token" | docker login "$registry" --username "$username" --password-stdin > "$work/login.log" 2>&1; then
  fail 'Registry login failed; check credentials, permissions and connectivity.'
fi
unset token GHCR_TOKEN HUB_PASSWD

probe() {
  local reference="$1" status message
  image_missing=false
  if docker buildx imagetools inspect "$reference" --raw > "$work/probe.log" 2>&1; then
    return
  else
    status=$?
  fi
  message="$(cat "$work/probe.log")"
  case "$status:$message" in
    "1:$reference: not found"|"1:ERROR: $reference: not found"|\
    "1:ERROR: manifest unknown: manifest unknown"|\
    "1:ERROR: name unknown: repository name not known to registry") image_missing=true ;;
    *) fail 'Registry inspection failed; absence was not confirmed.' ;;
  esac
}

verify() {
  local reference="$1" digest
  if ! docker buildx imagetools inspect "$reference" --format '{{json .Manifest}}' > "$work/manifest.json" 2> "$work/verify.log"; then
    fail 'Cannot inspect the published manifest.'
  fi
  digest="$(jq -er 'select(.manifests == null) | .digest' "$work/manifest.json")" || fail 'Expected one platform manifest.'
  [[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]] || fail 'Invalid manifest digest.'
  if ! docker buildx imagetools inspect "$repository@$digest" --format '{{json .Image}}' > "$work/config.json" 2> "$work/verify.log"; then
    fail 'Cannot inspect the image configuration.'
  fi
  jq -e --arg revision "$GITHUB_SHA" --arg version "$image_version" --arg source "$source_url" --argjson entry "$entrypoint" \
    '.os == "linux" and .architecture == "amd64" and .config.User == "65532:65532" and .config.Entrypoint == $entry and .config.Labels."org.opencontainers.image.revision" == $revision and .config.Labels."org.opencontainers.image.version" == $version and .config.Labels."org.opencontainers.image.source" == $source' \
    "$work/config.json" > /dev/null || fail 'Published image identity mismatch.'
  printf '%s\n' "$digest"
}

reference="$repository:$tag"
probe "$reference"
if [[ "$image_missing" == true ]]; then
  archive="$root/dist/ci/$module/xfer-$module-linux-amd64.tar.gz"
  if [[ "$module" == sync ]]; then
    archive="${XFER_SYNC_CANDIDATE_ARCHIVE:?Set the verified same-run Sync archive.}"
  fi
  [[ -s "$archive" ]] || fail 'Candidate image archive is missing.'
  gzip -dc "$archive" | docker load > "$work/load.log"
  candidate="xfer-$module:ci-${GITHUB_SHA:0:7}"
  verify_local "$candidate"
  docker tag "$candidate" "$reference"
  docker push "$reference"
else
  summary "Existing xfer-$module tag $tag found; checking identity."
fi
digest="$(verify "$reference")"
if [[ "$promote_latest" == true ]]; then
  docker buildx imagetools create --prefer-index=false --tag "$repository:latest" "$repository@$digest"
  latest_digest="$(verify "$repository:latest")"
  [[ "$latest_digest" == "$digest" ]] || fail 'latest does not match the verified release digest.'
fi
printf 'digest=%s\n' "$digest" >> "${GITHUB_OUTPUT:?}"
summary "Published $reference from $GITHUB_SHA; verified linux/amd64 digest $digest."
