# Changelog

## Relay 1.0.1 - 2026-12-25

- Show installer download, checksum, install and upgrade progress, including transfer size when the server omits a total.
- Show qshell download progress during `xfer init`; keep the published Relay 1.0.0 archives available for rollback.

## Relay 1.0.0 - 2026-12-24

- Promote the existing Relay CLI, installer and website defaults to 1.0.0 without changing the Sync 3.0.0 version.
- Keep the published Relay 0.3.0 archives and older website downloads available for rollback.

## Sync 3.0.0 - Unreleased

- Unify Sync naming and runtime paths under xfer-sync, with XFER_SYNC_ environment variables and xfer_sync_ metrics.
- Add GitHub GHCR and Gitea Hub image build workflows with SHA-bound development and fixed-version tags.
- Include opt-in dot flattening and last-write-wins ownership with persistent repository protection in SQLite schema 6.

## Relay 0.3.0 - 2026-12-14

- Breaking change: replace `xfer harbor` with `xfer hub`. Update scripts and aliases before upgrading.
- Select the Hub project with `-p` or `--project` before or after the image, archive or list. The flag takes precedence over an explicit `workflow.json` `harborProject`, then defaults to `public`. The `HARBOR_PROJECT` environment variable does not override this order.

## Relay 0.2.2 - 2026-12-13

- Resolve ordinary file downloads before image fallback, including exact file keys that resemble image names.
- Verify downloaded files and image archives before reporting success, and retain all remote objects without prompting for deletion.
- Keep Sync 1.3.2 and previously published fixed archives unchanged; advance Relay latest aliases to 0.2.2.

## Relay 0.2.1 - 2026-12-13

- Retain valid Qiniu multipart checkpoints, private snapshots and successful-file receipts across failures and cancellation.
- Report confirmed upload bytes, bound transient retries and stop child processes on cancellation.
- Preserve file concurrency while rejecting special files and upload sources that contain private state through paths, links or filesystem aliases.
- Keep Sync 1.3.2 and previously published fixed archives unchanged.

## Relay 0.2.0 - 2026-12-11

- Add interactive Qiniu Kodo and SSH/SFTP setup with verified qshell preparation.
- Add read-only `xfer test`, scoped Kodo file reception and filename-based SFTP transfers.
- Validate retained SFTP payload size, path and SHA256 before recovery publication.
- Provide four platform archives, fixed-version HTTPS installation, shell PATH setup and bilingual first-use guides.
- Organize Relay, Sync and website applications with independent Go modules and CI checks.

## Sync 1.3.2 - 2026-12-11

- Disable administration and metrics routes when their tokens are omitted.
- Preserve source-token inheritance, optional provider overrides, persisted queues and notification layouts.
- Supply complete Compose/configuration examples and independent registry digest verification.
