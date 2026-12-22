-- 入庫の予定（docs/adr/0052-stock-outlook.md）。在庫のシステムのマスタで、店舗 × カテゴリごとの入庫の曜日（1 が月曜）。
-- 欠品の見込みが、次の入庫の日を決めるのに読む。日次の集計が、元の DB から配る（配られた分で入れ替える）。

CREATE TABLE delivery_schedules (
  store_id    smallint NOT NULL REFERENCES stores,
  category_id smallint NOT NULL REFERENCES categories,
  day_of_week smallint NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
  PRIMARY KEY (store_id, category_id, day_of_week)
);

COMMENT ON TABLE delivery_schedules IS '入庫の予定';
COMMENT ON COLUMN delivery_schedules.store_id IS '店舗';
COMMENT ON COLUMN delivery_schedules.category_id IS 'カテゴリ';
COMMENT ON COLUMN delivery_schedules.day_of_week IS '入庫の曜日（1 が月曜）';
