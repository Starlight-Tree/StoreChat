# 開発コンテナ。Go・Node・PostgreSQL のクライアント・Hurl・Playwright（Chromium）・python3（予測は venv）。
# 版は固定する（Go の版を変えると、合成データが変わりうる。docs/adr/0006-synthetic-data.md）。
FROM golang:1.26.10 AS go
FROM node:24-slim AS node

FROM mcr.microsoft.com/devcontainers/base:trixie

COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
    && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx

# ベースのイメージの yarn の apt 鍵は期限切れで、apt-get update が失敗する
RUN rm -f /etc/apt/sources.list.d/yarn.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends postgresql-client python3 python3-venv libgomp1

# Hurl（API の E2E）。公式のリリースを SHA-256 で照合する
ARG HURL_VERSION=8.1.0
ARG HURL_SHA256_ARM64=74dce80fd6d9d6a8f70ec4af963c811184d35232798e1fe263897ecc4cf061dc
ARG HURL_SHA256_AMD64=c56222c8923d3940533ac3d7085f66cb6fa6c05639f33aaeef8d857ab70622f9
RUN set -eu; arch="$(dpkg --print-architecture)"; \
    case "$arch" in arm64) sum="$HURL_SHA256_ARM64" ;; amd64) sum="$HURL_SHA256_AMD64" ;; *) exit 1 ;; esac; \
    curl -fsSL -o /tmp/hurl.deb "https://github.com/Orange-OpenSource/hurl/releases/download/${HURL_VERSION}/hurl_${HURL_VERSION}_${arch}.deb"; \
    echo "$sum  /tmp/hurl.deb" | sha256sum -c -; \
    apt-get install -y /tmp/hurl.deb; \
    rm /tmp/hurl.deb

# Playwright の Chromium。版は frontend/package.json の @playwright/test と合わせる
ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
RUN npx -y playwright@1.65.2 install --with-deps chromium \
    && apt-get install -y --no-install-recommends fonts-noto-cjk \
    && chmod -R a+rX /ms-playwright \
    && rm -rf /root/.npm

ENV PATH=/usr/local/go/bin:/home/vscode/go/bin:$PATH
RUN echo 'export PATH=/usr/local/go/bin:/home/vscode/go/bin:$PATH' > /etc/profile.d/go.sh
