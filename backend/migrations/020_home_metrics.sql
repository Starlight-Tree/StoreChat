-- 最初の画面の「追っている指標」（docs/adr/0068-home-briefing.md）。その人ごとに 1 行、選んだ順に並べる。
-- 行が無い人は、初めの 4 つ（売上・客数・客単価・欠品のリスク）。名前と個数の検査は API がする。

CREATE TABLE home_metrics (
  user_id    integer     PRIMARY KEY REFERENCES users ON DELETE CASCADE,
  metrics    text[]      NOT NULL CHECK (cardinality(metrics) BETWEEN 1 AND 4),
  updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE home_metrics IS '最初の画面の追っている指標';
COMMENT ON COLUMN home_metrics.user_id IS 'ユーザー ID';
COMMENT ON COLUMN home_metrics.metrics IS '追っている指標の名前（選んだ順）';
COMMENT ON COLUMN home_metrics.updated_at IS '更新日時';
