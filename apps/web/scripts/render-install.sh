#!/usr/bin/env sh
set -eu

base="${XFER_RELEASE_BASE_URL:-http://localhost:4173/releases}"
escaped_base=$(printf '%s' "${base%/}" | sed 's/[\\&|]/\\&/g')
version="${XFER_VERSION:-0.1.0-local.20261210.2}"
case "$version" in ''|[!0-9]*|*[!a-zA-Z0-9._-]*) printf 'Invalid fixed release version\n' >&2; exit 2 ;; esac
sed -e "s|DEFAULT_RELEASE_BASE_URL=\"[^\"]*\"|DEFAULT_RELEASE_BASE_URL=\"$escaped_base\"|" -e "s|DEFAULT_VERSION=\"[^\"]*\"|DEFAULT_VERSION=\"$version\"|" public/install.sh > dist/install.sh
chmod +x dist/install.sh
