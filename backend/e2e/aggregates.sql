-- E2E の集計テーブル（集計のページ。docs/adr/0042-warehouse-batch.md）。fixture.sql の店舗・商品（新宿店・渋谷店、牛乳・緑茶）の、手で足し算できる値。
-- 本番では、BigQuery の集計を戻した結果が入る。ここでは値を直接入れる。fixture.sql の次に流す（scripts/e2e.sh）。
-- 2026-11（新宿店 売上 900・渋谷店 1,800）、2026-10、前の年の 2025-11 の 3 か月。店舗 × 商品・時間帯は 2026-11 だけ。
INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received,
  stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount) VALUES
  ('2026-11-01', 1, 900, 5, 9, 5, 10, 1, 4, 30, 2, 6, 3, 2, 450),
  ('2026-11-01', 2, 1800, 9, 12, 6, 4, 2, 4, 36, 2, 4, 2, 1, 600),
  ('2026-10-01', 1, 1400, 7, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
  ('2026-10-01', 2, 1200, 8, 6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
  ('2025-11-01', 1, 600, 3, 6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
  ('2025-11-01', 2, 1500, 7, 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0);

INSERT INTO agg_store_hour_month (year_month, store_id, hour, sales_amount) VALUES
  ('2026-11-01', 1, 8, 300), ('2026-11-01', 1, 9, 600),
  ('2026-11-01', 2, 8, 600), ('2026-11-01', 2, 9, 1200);

-- 全店: 牛乳 1,500（A）・緑茶 1,200（C）。累計が全体の 70% 以下が A、90% 以下が B、残りが C
INSERT INTO agg_product_month (year_month, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales, abc_class) VALUES
  ('2026-11-01', 101, 1500, 8, 2, 4, 1, 1500, 'A'),
  ('2026-11-01', 102, 1200, 6, 1, 4, 2, 2700, 'C');
INSERT INTO agg_store_product_month (year_month, store_id, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales, abc_class) VALUES
  ('2026-11-01', 1, 101, 600, 3, 1, 2, 1, 600, 'A'),
  ('2026-11-01', 1, 102, 300, 2, 0, 2, 2, 900, 'C'),
  ('2026-11-01', 2, 101, 900, 5, 1, 2, 1, 900, 'A'),
  ('2026-11-01', 2, 102, 900, 4, 1, 2, 2, 1800, 'C');
