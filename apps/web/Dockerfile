ARG RUNTIME_IMAGE=hub.vlb.cn/public/caddy:2.11.1-dns-l4
FROM ${RUNTIME_IMAGE}
LABEL org.opencontainers.image.title="xfer-web"
# The build context is dist/ci/web, with the same static archive offered for download.
ADD xfer-web.tar.gz /site/
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["caddy", "file-server", "--root", "/site", "--listen", ":8080"]
