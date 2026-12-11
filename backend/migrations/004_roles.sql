-- ロール別の見える範囲（docs/adr/0014-roles.md）。今いるユーザーは、本部になる。

ALTER TABLE users
  ADD COLUMN role text NOT NULL DEFAULT 'hq' CHECK (role IN ('hq', 'manager')),
  ADD COLUMN store_id smallint REFERENCES stores,
  ADD CONSTRAINT users_manager_has_store CHECK ((role = 'manager') = (store_id IS NOT NULL));
COMMENT ON COLUMN users.role IS '役割（本部・店長）';
COMMENT ON COLUMN users.store_id IS '担当の店舗';

-- 店長向けの欠品。v_stockouts_product_month は、店舗を合計しているので絞れない
CREATE VIEW v_stockouts_store_product_month AS
SELECT date_trunc('month', i.day_date::timestamp)::date AS year_month,
       i.store_id,
       i.product_id,
       p.product_name,
       count(*) FILTER (WHERE i.stocked_out) AS stockout_days
FROM inventory_daily i
JOIN products p ON p.product_id = i.product_id
GROUP BY 1, i.store_id, i.product_id, p.product_name;
