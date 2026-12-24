#!/usr/bin/env bash
set +x
set -euo pipefail

fail() { printf '%s\n' "$1" >&2; exit 1; }
[[ "${SOURCE_SHA:-}" =~ ^[a-f0-9]{40}$ ]] || fail 'Expected the full source revision.'
[[ "${SOURCE_DIGEST:-}" =~ ^sha256:[a-f0-9]{64}$ ]] || fail 'Expected the verified GHCR digest.'
[[ "${HUB_HOST:-}" == hub.vlb.cn ]] || fail 'HUB_HOST must be the approved Hub hostname.'
[[ -n "${HUB_USER:-}" && -n "${HUB_PASSWD:-}" ]] || fail 'Hub credentials are missing.'

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
export DOCKER_CONFIG="$work/auth"
mkdir -m 700 "$DOCKER_CONFIG"
if ! printf '%s' "$HUB_PASSWD" | docker login "$HUB_HOST" --username "$HUB_USER" --password-stdin > /dev/null 2>&1; then
  fail 'Hub login failed.'
fi
unset HUB_PASSWD

source="ghcr.io/ivlb/xfer-sync@$SOURCE_DIGEST"
target="$HUB_HOST/public/vlb/xfer-sync:dev-${SOURCE_SHA:0:7}"
if docker buildx imagetools inspect "$target" --format '{{json .Manifest}}' > "$work/target.json" 2> "$work/probe.log"; then
  existing="$(jq -er 'select(.manifests == null) | .digest' "$work/target.json")"
  [[ "$existing" == "$SOURCE_DIGEST" ]] || fail 'Hub tag already points to a different digest.'
else
  status=$?
  case "$status:$(cat "$work/probe.log")" in
    "1:ERROR: $target: not found"|"1:ERROR: manifest unknown: manifest unknown"|\
    "1:ERROR: name unknown: repository name not known to registry") ;;
    *) fail 'Hub tag lookup failed without proving absence.' ;;
  esac
  docker buildx imagetools create --prefer-index=false --tag "$target" "$source" > /dev/null
fi
remote="$(docker buildx imagetools inspect "$target" --format '{{json .Manifest}}' |
  jq -er 'select(.manifests == null) | .digest | select(test("^sha256:[a-f0-9]{64}$"))')"
[[ "$remote" == "$SOURCE_DIGEST" ]] || fail 'Hub digest differs from the verified GHCR digest.'
printf 'Mirrored %s to %s; source digest %s; Hub digest %s.\n' "$source" "$target" "$SOURCE_DIGEST" "$remote" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
