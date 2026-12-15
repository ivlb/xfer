#!/bin/sh
set -eu

generated=$(mktemp -d)
trap 'rm -rf "$generated"' 0
trap 'exit 1' HUP INT TERM
sh scripts/entrypoint.sh --render "$generated" public/install.sh
./node_modules/.bin/vite build --emptyOutDir
cp "$generated/site-config.json" "$generated/install.sh" dist/
# The archive is extracted with its file modes and served by a different UID.
find dist -type d -exec chmod 755 {} +
find dist -type f -exec chmod 644 {} +
chmod 755 dist/install.sh
