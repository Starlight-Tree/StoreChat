-- E2E の既知のデータ。値は手で足し算できる大きさにする（ADR-0005）。
-- データの最終日は 2026-11-30 なので、期間を省くと 2026-09-01〜2026-11-30 になる。
INSERT INTO regions (region_id, region_name) VALUES (1, '関東');
INSERT INTO categories (category_id, category_name) VALUES (1, '飲料');
INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES
  (1, '新宿店', 1, 'station'),
  (2, '渋谷店', 1, 'station');
INSERT INTO products (product_id, product_name, category_id, base_price) VALUES
  (101, '牛乳 1L', 1, 200),
  (102, '緑茶 500ml', 1, 150);
INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
  ('2026-08-31', 1, false, false),
  ('2026-09-01', 2, false, false),
  ('2026-09-30', 3, false, false),
  ('2026-10-15', 4, false, false),
  ('2026-11-30', 1, false, false);

-- 月×店舗の合計:  9月 新宿 2,600 渋谷 1,000 / 10月 新宿 1,400 渋谷 1,200 / 11月 新宿 900 渋谷 1,800
INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
  ('2026-08-31', 1, 101, 100, 200, 20000),  -- 期間の外
  ('2026-09-01', 1, 101, 10, 200, 2000),
  ('2026-09-30', 1, 102, 4, 150, 600),
  ('2026-09-01', 2, 101, 5, 200, 1000),
  ('2026-10-15', 1, 101, 7, 200, 1400),
  ('2026-10-15', 2, 102, 8, 150, 1200),
  ('2026-11-30', 1, 101, 3, 200, 600),
  ('2026-11-30', 1, 102, 2, 150, 300),
  ('2026-11-30', 2, 101, 9, 200, 1800);
