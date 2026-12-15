# 构建契约

- Both providers MUST build relay, sync and web from one exact checked-out revision.
- Gitea MUST launch all three packages concurrently within one runner slot using Hub toolchain images by default. A failed package MUST block publication while other completed packages remain available.
- Relay MUST package darwin/amd64, darwin/arm64, linux/amd64 and linux/arm64 with existing release.json and SHA256 protocol.
- Sync MUST build linux/amd64 with module VERSION, source/revision labels, non-root runtime and /xfer-sync entrypoint. Publication MUST consume the same-run image artifact.
- Web MUST contain only fresh Vite output and rendered installer, with fixed Relay release version.
- Gitea MUST package the Web static archive into a non-root linux/amd64 image on port 8080. Only successful dev builds in hlb/xfer MAY publish the same-run Web image to public/xfer-web:dev-<short-sha> and MUST verify its digest and identity.
- Artifacts MUST record source SHA and checksums. Functional tests SHALL remain user-owned in this change.
- PRs MUST build without publishing credentials. Revision images MAY be published only from Gitea dev or GitHub main. Only sync-v tags matching Sync VERSION MAY publish stable Sync tags and latest.
- Bare v tags MUST refer to root Relay VERSION. Invalid tags MUST fail before registry login.
- No job SHALL deploy production services or change Registry visibility. Gitea checkout SHALL support its automatic job token.
