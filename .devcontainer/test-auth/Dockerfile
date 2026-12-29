# Auth エミュレーター（開発コンテナの画面用 auth と、ルートの Compose の auth-emulator。docs/adr/0029-identity-platform-login.md）。
# firebase-tools を直接動かす。本番には使わない。
# テストは、開発コンテナの中で、同じ版の firebase-tools を、テストの間だけ動かす（scripts/tools.sh が入れる。
# docs/adr/0085-test-services-per-run.md）。版を上げるときは、scripts/tools.sh と .github/actions/auth-emulator/action.yml もそろえる。
FROM node:24-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends curl \
    && rm -rf /var/lib/apt/lists/* \
    && npm install -g firebase-tools@16.0.1 \
    && npm cache clean --force

WORKDIR /emulator
RUN printf '{"emulators":{"auth":{"port":9099,"host":"0.0.0.0"}}}' > firebase.json

EXPOSE 9099
CMD ["firebase", "emulators:start", "--only", "auth", "--project", "storechat-test"]
