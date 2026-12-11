(
  set -eu
  source_image='hub.example.invalid/public/smoke:v1'
  target_image='acr.example.invalid/public/smoke:v1'
  docker login hub.example.invalid
  docker login acr.example.invalid
  source_digest=$(docker buildx imagetools inspect "$source_image" --format '{{.Manifest.Digest}}')
  target_digest=$(docker buildx imagetools inspect "$target_image" --format '{{.Manifest.Digest}}')
  printf '%s\n' "$source_digest" | grep -Eq '^sha256:[0-9a-f]{64}$'
  printf '%s\n' "$target_digest" | grep -Eq '^sha256:[0-9a-f]{64}$'
  printf 'Source: %s@%s\nTarget: %s@%s\n' "$source_image" "$source_digest" "$target_image" "$target_digest"
  if [ "$source_digest" != "$target_digest" ]; then
    printf 'FAIL: top-level digests differ\n' >&2
    exit 1
  fi
  printf 'PASS: identical top-level manifest/index digest\n'
)