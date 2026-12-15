# Xfer Sync

> 本分支的统一命名候选尚未发布。使用当前配置时，先在源码根目录构建 `make sync-image LOCAL_IMAGE=xfer-sync:3.0.0-local` 并将 `.env` 中 `XFER_SYNC_IMAGE` 设为该镜像。下方公开 1.3.2 镜像应配合其发布 revision 的模板；升级旧数据卷见[部署说明](docs/deployment.md)。

Xfer Sync 接收 Zot / Harbor OCI 事件，按路由复制镜像，使用 SQLite 持久队列与通知 outbox。模块名、二进制和镜像统一为 `xfer-sync`；VERSION/CHANGELOG 独立于 Relay 和官网。[来源与授权说明](SOURCE.md)。

需要 Go 1.27.4，容器验收另需 Docker Compose、Python 3 和 OpenSSL。从仓库根执行：

```sh
make sync-setup sync-check sync-test-race sync-build
make sync-image LOCAL_IMAGE=xfer-sync:3.0.0
XFER_SYNC_TEST_IMAGE=xfer-sync:3.0.0 make sync-test-container sync-test-notification
```

也可在本目录执行 `make setup check test-race build image`。Docker build context 是 apps/sync/，二进制在 bin/xfer-sync。`make test-e2e` 是本地二进制与隔离 Zot 回归；tests/e2e/container.py 验证候选镜像真实 Compose 推送与恢复，tests/e2e/notification_card.py 验证双目标 digest、outbox sent、本地 HTTPS 捕获及已批准卡片布局，只允许本地捕获，无真实群发送入口。运行证据在忽略的 artifacts/，不代表云端验收。

首次部署复制 deploy/config.example.yaml 到 deploy/config.yaml、deploy/.env.example 到 deploy/.env，修改脱敏端点并在本地注入秘密，再执行 `make up`。部署前核验固定版本与 digest；官网同时提供固定版本归档与 SHA256。

- [部署](docs/deployment.md)、[公开示例](docs/public-deployment.md)、[Compose](deploy/compose.yaml)
- [配置](docs/configuration.md)、[通知](docs/notifications.md)、[架构](docs/architecture.md)
- [第三方 API](docs/public-api.md)、[OpenAPI](contracts/openapi.yaml)、[配置 schema](contracts/config.schema.json)
- [Zot 事件](docs/zot-events.md)、[Harbor Webhook](docs/harbor-webhook.md)

`make release-image` 保留人工发布入口，需显式 REGISTRY/DOCKER_USER/DOCKER_PASSWORD/IMAGE_TAG，稳定标签必须等于 VERSION，保留原脚本的 latest 更新行为；根 `make sync-release-image` 转发此入口。CI 只验证，不调用发布、部署、登录和推送脚本。SQLite schema 6 需要匹配镜像；回滚须停服、恢复升级前一致性备份并使用匹配镜像。

未发布候选支持目标仓库点分隔扁平化和显式覆盖。带 tag 的事件建立归属，未确认的可变 PUT 持久隔离对应目标。具体配置和恢复条件见 [TCR 仓库路径扁平化](docs/configuration.md#tcr-仓库路径扁平化)。

镜像构建由 GitHub Actions 发布到 GHCR、Gitea Actions 发布到配置的 Hub。3.0.0 的触发方式、凭据和 digest 交付规则见[开发指南](../../docs/development.md#双平台镜像流水线)。
