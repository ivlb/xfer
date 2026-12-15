#!/bin/sh
set -eu

# Compatibility for local callers that still render the bare-version installer.
generated=$(mktemp -d)
trap 'rm -rf "$generated"' 0
trap 'exit 1' HUP INT TERM
XFER_RELEASE_BASE_URL="${XFER_RELEASE_BASE_URL:-https://xfer.vlb.cn/releases}" \
  sh scripts/entrypoint.sh --render "$generated" public/install.sh
cp "$generated/site-config.json" "$generated/install.sh" dist/
chmod 755 dist/install.sh
