# 予測を作るプログラムのイメージ（docs/adr/0012-forecasting.md）。接続先は、環境変数 DATABASE_URL で渡す。
# 本番の AlloyDB へは、同じコンテナの中の中継を通す（start.sh。docs/adr/0089-forecast-after-batch.md）。手元では使わない
FROM --platform=linux/amd64 gcr.io/alloydb-connectors/alloydb-auth-proxy:1.18.0 AS proxy

FROM python:3.13-slim
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1
# LightGBM が使う OpenMP のライブラリ
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY --from=proxy /alloydb-auth-proxy /usr/local/bin/
COPY baseline.py event.py metrics.py model.py run.py start.sh ./
# root 以外で動かす
USER nobody
ENTRYPOINT ["sh", "start.sh"]
