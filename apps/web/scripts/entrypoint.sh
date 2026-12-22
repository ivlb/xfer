#!/bin/sh
set -eu
export LC_ALL=C

invalid() {
  printf 'xfer web: invalid %s\n' "$1" >&2
  exit 2
}

matches() {
  case "$1" in ''|*[!a-zA-Z0-9._:/@-]*) return 1 ;; esac
  printf '%s\n' "$1" | grep -Eq "$2"
}

label='[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?'
host="$label(\.$label)*"
origin="$host(:[0-9]{1,5})?"
segment='[a-zA-Z0-9._-]+'
path="(/$segment)+"
version='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[a-zA-Z0-9]+([.-][a-zA-Z0-9]+)*)?'

valid_port() {
  case "$1" in
    *:*) port=${1##*:}; [ "$port" -ge 1 ] && [ "$port" -le 65535 ] ;;
  esac
}

valid_url() {
  matches "$1" "$2" || return 1
  case "$1/" in */./*|*/../*) return 1 ;; esac
  case "$1" in
    *://*) authority=${1#*://}; valid_port "${authority%%/*}" ;;
  esac
}

read_config() {
  sed -n "s/^  \"$1\": \"\([^\"]*\)\"[,]*$/\1/p" /site/site-config.json
}

if [ "${1:-}" = --render ]; then
  output=$2
  template=$3
  profile=${XFER_PROFILE-github}
  relay_version=${XFER_VERSION-0.3.0}
  sync_version=${XFER_SYNC_VERSION-3.0.0}
  script_dir=$(CDPATH= cd "$(dirname "$0")" && pwd)
  web_version=${XFER_WEB_VERSION-$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$script_dir/../package.json" | head -n 1)}
  release_mode=tagged
  if [ "${XFER_RELEASE_BASE_URL+x}" ]; then release_mode=bare; fi
else
  [ "$#" -eq 0 ] || invalid 'entrypoint arguments'
  profile=$(read_config profile)
  [ "$profile" = gitea ] || invalid XFER_PROFILE
  template=/site/install.sh
  built_relay_version=$(read_config relayVersion)
  relay_version=${XFER_VERSION-$built_relay_version}
  sync_version=${XFER_SYNC_VERSION-$(read_config syncVersion)}
  web_version=${XFER_WEB_VERSION-$(read_config webVersion)}
  release_mode=$(read_config releaseMode)
  if [ "${XFER_RELEASE_BASE_URL+x}" ]; then release_mode=tagged; fi
fi

case "$profile" in
  github)
    default_site=https://xfer.vlb.cn
    default_repository=https://github.com/ivlb/xfer
    image_repository=ghcr.io/ivlb/xfer-sync
    ;;
  gitea)
    default_site=https://xfer.helibin.com
    default_repository=https://git.vlb.cn/hlb/xfer
    image_repository=hub.vlb.cn/public/vlb/xfer-sync
    ;;
  *) invalid XFER_PROFILE ;;
esac

if [ "${1:-}" != --render ]; then
  default_site=$(read_config siteURL)
  default_repository=$(read_config repositoryURL)
fi
site_url=${XFER_SITE_URL-$default_site}
site_url=${site_url%/}
repository_url=${XFER_REPOSITORY_URL-$default_repository}
repository_url=${repository_url%/}
default_release_base=$repository_url/releases/download
default_relay_tag=relay-v$relay_version
default_image=$image_repository:$sync_version
if [ "${1:-}" != --render ]; then
  if [ "${XFER_REPOSITORY_URL+x}" != x ]; then default_release_base=$(read_config releaseBase); fi
  if [ "$relay_version" = "$built_relay_version" ]; then default_relay_tag=$(read_config relayTag); fi
  if [ "${XFER_SYNC_VERSION+x}" != x ]; then default_image=$(read_config syncImage); fi
fi
release_base=${XFER_RELEASE_BASE_URL-$default_release_base}
release_base=${release_base%/}
relay_tag=${XFER_RELAY_TAG-$default_relay_tag}
sync_image=${XFER_SYNC_IMAGE-$default_image}

valid_url "$site_url" "^https://$origin$" || invalid XFER_SITE_URL
valid_url "$repository_url" "^https://$origin$path$" || invalid XFER_REPOSITORY_URL
matches "$relay_version" "^$version$" || invalid XFER_VERSION
matches "$sync_version" "^$version$" || invalid XFER_SYNC_VERSION
matches "$web_version" "^$version$" || invalid XFER_WEB_VERSION
case "$relay_tag" in "relay-v$relay_version"|"v$relay_version") ;; *) invalid XFER_RELAY_TAG ;; esac
image_component='[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*'
matches "$sync_image" "^$origin(/$image_component)+(:[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}|@sha256:[0-9a-f]{64})$" &&
  valid_port "${sync_image%%/*}" || invalid XFER_SYNC_IMAGE

installer_base=$release_base
case "$release_mode" in
  tagged)
    valid_url "$release_base" "^https://$origin$path$" || invalid XFER_RELEASE_BASE_URL
    ;;
  bare)
    valid_url "$release_base" "^(https?://$origin)?$path$" || invalid XFER_RELEASE_BASE_URL
    case "$release_base" in /*) installer_base=$site_url$release_base ;; esac
    ;;
  *) invalid releaseMode ;;
esac

if [ "${1:-}" != --render ]; then
  output=$(mktemp -d /tmp/xfer-web.XXXXXX)
  # Keep immutable assets in the image and only write the two runtime files.
  for asset in /site/*; do
    case "${asset##*/}" in site-config.json|install.sh) ;; *) ln -s "$asset" "$output/" ;; esac
  done
fi

cat > "$output/site-config.json" <<CONFIG
{
  "profile": "$profile",
  "siteURL": "$site_url",
  "repositoryURL": "$repository_url",
  "releaseBase": "$release_base",
  "releaseMode": "$release_mode",
  "relayVersion": "$relay_version",
  "relayTag": "$relay_tag",
  "webVersion": "$web_version",
  "syncVersion": "$sync_version",
  "syncImage": "$sync_image"
}
CONFIG

sed \
  -e "s|^DEFAULT_RELEASE_BASE_URL=.*|DEFAULT_RELEASE_BASE_URL=\"$installer_base\"|" \
  -e "s|^DEFAULT_VERSION=.*|DEFAULT_VERSION=\"$relay_version\"|" \
  -e "s|^DEFAULT_RELEASE_TAG=.*|DEFAULT_RELEASE_TAG=\"$relay_tag\"|" \
  -e "s|^DEFAULT_RELEASE_MODE=.*|DEFAULT_RELEASE_MODE=\"$release_mode\"|" \
  "$template" > "$output/install.sh"
chmod 755 "$output/install.sh"

if [ "${1:-}" != --render ]; then
  exec caddy file-server --root "$output" --listen :8080
fi
