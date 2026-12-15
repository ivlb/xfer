#!/usr/bin/env bash
set -euo pipefail
[[ "${GITHUB_REPOSITORY:-}" == ivlb/xfer && "${GITHUB_REF:-}" == refs/heads/main ]]
: "${CLOUDFLARE_ACCOUNT_ID:?}" "${CLOUDFLARE_API_TOKEN:?}"
wrangler=(npx --yes wrangler@4.165.0)
active() {
  "${wrangler[@]}" deployments list --json | jq -er '
    max_by(.created_on) | select((.versions | length) == 1 and .versions[0].percentage == 100) |
    [.id, .versions[0].version_id] | map(select(type == "string" and length > 0)) | select(length == 2) | @tsv'
}
"${wrangler[@]}" deploy --dry-run
previous="$(active)"
printf 'Previous deployment and version: %s\n' "$previous" | tee -a "$GITHUB_STEP_SUMMARY"
[[ "$(active)" == "$previous" ]] || exit 1
"${wrangler[@]}" deploy --message "xfer $GITHUB_SHA" | tee "$RUNNER_TEMP/xfer-deploy.log"
version="$(sed -nE 's/^Current Version ID: ([0-9a-f-]+).*$/\1/p' "$RUNNER_TEMP/xfer-deploy.log" | tail -1)"
[[ -n "$version" && "$(active)" == *$'\t'"$version" ]] || { echo 'Cannot confirm deployment ownership; inspect Workers.' >&2; exit 1; }
for delay in 3 10 20; do
  sleep "$delay"
  if (cd ../.. && python3 scripts/stage-web.py --verify); then exit 0; fi
done
if [[ "$(active)" == *$'\t'"$version" ]]; then
  "${wrangler[@]}" rollback "${previous#*$'\t'}" --name xfer-web --yes
  (cd ../.. && python3 scripts/stage-web.py --verify-rollback)
fi
exit 1
