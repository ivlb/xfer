ARG GO_IMAGE=hub.vlb.cn/public/docker/golang:1.27.4
ARG NODE_IMAGE=hub.vlb.cn/public/node:22-alpine

FROM ${GO_IMAGE} AS relay-build
WORKDIR /src
ARG GOPROXY=https://goproxy.cn
ENV GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY apps/relay/ apps/relay/
COPY apps/web/scripts/package-release.sh apps/web/scripts/
ARG REVISION
ARG VERSION
RUN XFER_ARCHIVE_REVISION="$REVISION" XFER_RELEASE_DIR=/packages \
    PLATFORMS='darwin/amd64 darwin/arm64 linux/amd64 linux/arm64' \
    sh apps/web/scripts/package-release.sh

FROM scratch AS relay
COPY --from=relay-build /packages/latest/ /

FROM ${NODE_IMAGE} AS web-build
WORKDIR /src
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund --registry=https://mirrors.tencent.com/npm/
COPY apps/web/ ./
ARG RELAY_VERSION
RUN VITE_XFER_RELEASE_BASE_URL=https://xfer.vlb.cn/releases VITE_XFER_VERSION="$RELAY_VERSION" npm run build \
    && XFER_VERSION="$RELAY_VERSION" sh scripts/render-install.sh \
    && tar -czf /xfer-web.tar.gz -C dist .

FROM scratch AS web
COPY --from=web-build /xfer-web.tar.gz /
