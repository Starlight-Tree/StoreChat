# Auth エミュレーター（開発コンテナの画面用 auth と、テスト用 test-auth。docs/adr/0029-identity-platform-login.md）。
# firebase-tools を直接動かす。本番には使わない。
FROM node:24-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends curl \
    && rm -rf /var/lib/apt/lists/* \
    && npm install -g firebase-tools@15.39.0 \
    && npm cache clean --force

WORKDIR /emulator
RUN printf '{"emulators":{"auth":{"port":9099,"host":"0.0.0.0"}}}' > firebase.json

EXPOSE 9099
CMD ["firebase", "emulators:start", "--only", "auth", "--project", "storechat-test"]
