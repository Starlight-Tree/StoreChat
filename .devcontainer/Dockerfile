# 開発コンテナ。OS の土台・Nix 本体・python3（予測は venv）・Playwright（Chromium）。
# Go・Node・psql・Hurl・govulncheck は、Nix で入れる（nix/flake.nix、scripts/tools.sh。docs/adr/0050-nix-tools.md）。
# 版は固定する（Go の版を変えると、合成データが変わりうる。docs/adr/0006-synthetic-data.md）。
# Playwright の取得にだけ使う（Node は、イメージに残さない）
FROM node:24-slim AS node

FROM mcr.microsoft.com/devcontainers/base:trixie

# ベースのイメージの yarn の apt 鍵は期限切れで、apt-get update が失敗する
RUN rm -f /etc/apt/sources.list.d/yarn.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends python3 python3-venv libgomp1 xz-utils

# Nix（1 人用。デーモンなし）。公式のインストーラーを SHA-256 で照合する。
# 版を上げたら、ボリューム nix-store を消して作り直す（古いボリュームには、新しい Nix が入らない）
ARG NIX_VERSION=2.36.1
ARG NIX_INSTALL_SHA256=70747cfedea7aa9306e0aed7344736d95602c7c85578a2d4b5f23e9a3f1bcd36
RUN install -d -o vscode -g vscode /nix \
    && install -d /etc/nix \
    && printf 'experimental-features = nix-command flakes\nsandbox = false\n' > /etc/nix/nix.conf
USER vscode
RUN curl -fsSL -o /tmp/nix-install "https://releases.nixos.org/nix/nix-${NIX_VERSION}/install" \
    && echo "${NIX_INSTALL_SHA256}  /tmp/nix-install" | sha256sum -c - \
    && USER=vscode sh /tmp/nix-install --no-daemon --no-channel-add --no-modify-profile \
    && rm /tmp/nix-install
USER root

# Playwright の Chromium。版は frontend/package.json の @playwright/test と合わせる
ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
RUN --mount=type=bind,from=node,source=/usr/local,target=/opt/node \
    PATH=/opt/node/bin:$PATH npx -y playwright@1.66.1 install --with-deps chromium \
    && apt-get install -y --no-install-recommends fonts-noto-cjk \
    && chmod -R a+rX /ms-playwright \
    && rm -rf /root/.npm

# ツールは、scripts/tools.sh が /nix/var/nix/profiles/storechat に入れる
ENV PATH=/nix/var/nix/profiles/storechat/bin:/home/vscode/.nix-profile/bin:/home/vscode/go/bin:$PATH
RUN echo 'export PATH=/nix/var/nix/profiles/storechat/bin:/home/vscode/.nix-profile/bin:/home/vscode/go/bin:$PATH' > /etc/profile.d/storechat-tools.sh
