#!/usr/bin/env bash
set -euo pipefail

# Preserve the Sync entrypoint used by the GitHub workflow.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
exec bash "$root/scripts/ci-image.sh" sync "$@"
