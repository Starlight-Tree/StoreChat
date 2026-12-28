# 予測を作るプログラムのイメージ（docs/adr/0012-forecasting.md）。接続先は、環境変数 DATABASE_URL で渡す。
FROM python:3.13-slim
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1
# LightGBM が使う OpenMP のライブラリ
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY baseline.py event.py metrics.py model.py run.py ./
# root 以外で動かす
USER nobody
ENTRYPOINT ["python", "run.py"]
