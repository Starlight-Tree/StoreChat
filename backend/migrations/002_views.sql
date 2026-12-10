-- 分析用のビュー（docs/design.md の「ビュー」）。集計は、テーブルではなくビューを読む。
-- 年月は、月の 1 日の日付。date を timestamp にしてから切り捨て、時間帯の設定に左右されないようにする。

CREATE VIEW v_sales AS
SELECT s.day_date,
       date_trunc('month', c.day_date::timestamp)::date AS year_month,
       c.day_of_week,
       s.store_id,
       st.store_name,
       st.region_id,
       r.region_name,
       s.product_id,
       p.product_name,
       p.category_id,
       cat.category_name,
       s.units,
       s.sales_amount
FROM sales_daily s
JOIN calendar_days c ON c.day_date = s.day_date
JOIN stores st ON st.store_id = s.store_id
JOIN regions r ON r.region_id = st.region_id
JOIN products p ON p.product_id = s.product_id
JOIN categories cat ON cat.category_id = p.category_id;

CREATE VIEW v_hourly_sales AS
SELECT h.day_date,
       date_trunc('month', c.day_date::timestamp)::date AS year_month,
       h.hour,
       h.store_id,
       st.store_name,
       st.region_id,
       r.region_name,
       h.sales_amount
FROM hourly_sales h
JOIN calendar_days c ON c.day_date = h.day_date
JOIN stores st ON st.store_id = h.store_id
JOIN regions r ON r.region_id = st.region_id;

CREATE VIEW v_inventory_store_month AS
WITH daily_stock AS (
  SELECT day_date, store_id, sum(stock_end) AS stock
  FROM inventory_daily
  GROUP BY day_date, store_id
), monthly_stock AS (
  SELECT date_trunc('month', day_date::timestamp)::date AS year_month,
         store_id,
         avg(stock) AS avg_stock,
         (array_agg(stock ORDER BY day_date DESC))[1] AS month_end_stock
  FROM daily_stock
  GROUP BY 1, 2
), monthly_sales AS (
  SELECT date_trunc('month', day_date::timestamp)::date AS year_month,
         store_id,
         sum(units) AS units_sold
  FROM sales_daily
  GROUP BY 1, 2
)
SELECT ms.year_month,
       ms.store_id,
       st.store_name,
       s.units_sold,
       ms.avg_stock,
       ms.month_end_stock,
       s.units_sold / NULLIF(ms.avg_stock, 0) AS turnover,
       s.units_sold::numeric / NULLIF(s.units_sold + ms.month_end_stock, 0) AS sell_through
FROM monthly_stock ms
JOIN monthly_sales s ON s.year_month = ms.year_month AND s.store_id = ms.store_id
JOIN stores st ON st.store_id = ms.store_id;

CREATE VIEW v_stockouts_product_month AS
SELECT date_trunc('month', i.day_date::timestamp)::date AS year_month,
       i.product_id,
       p.product_name,
       count(*) FILTER (WHERE i.stocked_out) AS stockout_days
FROM inventory_daily i
JOIN products p ON p.product_id = i.product_id
GROUP BY 1, i.product_id, p.product_name;

CREATE VIEW v_customers_store_month AS
WITH monthly_customers AS (
  SELECT date_trunc('month', day_date::timestamp)::date AS year_month,
         store_id,
         sum(customers) AS customers
  FROM store_daily
  GROUP BY 1, 2
), monthly_sales AS (
  SELECT date_trunc('month', day_date::timestamp)::date AS year_month,
         store_id,
         sum(sales_amount) AS sales_amount
  FROM sales_daily
  GROUP BY 1, 2
)
SELECT c.year_month,
       c.store_id,
       st.store_name,
       c.customers,
       s.sales_amount,
       s.sales_amount::numeric / NULLIF(c.customers, 0) AS avg_spend
FROM monthly_customers c
JOIN monthly_sales s ON s.year_month = c.year_month AND s.store_id = c.store_id
JOIN stores st ON st.store_id = c.store_id;

CREATE VIEW v_repeat_region_month AS
WITH member_month AS (
  SELECT date_trunc('month', v.day_date::timestamp)::date AS year_month,
         st.region_id,
         v.member_id,
         count(*) AS visits
  FROM member_visits v
  JOIN stores st ON st.store_id = v.store_id
  GROUP BY 1, 2, 3
)
SELECT m.year_month,
       m.region_id,
       r.region_name,
       count(*) AS visiting_members,
       count(*) FILTER (WHERE m.visits >= 2) AS repeat_members,
       (count(*) FILTER (WHERE m.visits >= 2))::numeric / NULLIF(count(*), 0) AS repeat_rate
FROM member_month m
JOIN regions r ON r.region_id = m.region_id
GROUP BY m.year_month, m.region_id, r.region_name;

CREATE VIEW v_forecast_accuracy AS
SELECT sc.run_id,
       fr.method,
       fr.trained_until,
       sc.product_id,
       p.product_name,
       sc.metric,
       sc.score,
       sc.baseline_score
FROM forecast_scores sc
JOIN forecast_runs fr ON fr.run_id = sc.run_id
JOIN products p ON p.product_id = sc.product_id;
