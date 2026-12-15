.DEFAULT_GOAL := help

.PHONY: help install dev build preview deploy

help:
	@printf '%s\n' 'make install  Install web dependencies' \
		'make dev      Start Vite dev server' \
		'make build    Build the static website' \
		'make preview  Preview the production build' \
		'make deploy   Deploy prepared dist to Cloudflare Workers'

install:
	npm install

dev:
	npm run dev

build:
	sh scripts/build-site.sh
	@if [ -n "$${XFER_RELEASE_BASE_URL:-}" ] && [ -d ../../dist/releases ]; then cp -R ../../dist/releases dist/; fi

preview:
	npm run preview

deploy:
	pnpx wrangler@4.165.0 deploy
