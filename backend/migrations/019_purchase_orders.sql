-- 発注と、商品ごとの入荷までの日数（docs/adr/0066-order-lead-time.md）。在庫のシステムの表で、日次の集計が元の DB から配る
-- （発注は発注日の月ごとに入れ替え、入荷までの日数は配られた分で入れ替える）。発注点が「次に発注できる入庫まで」を出すのに読む。

CREATE TABLE lead_times (
  product_id integer  PRIMARY KEY REFERENCES products,
  lead_days  smallint NOT NULL CHECK (lead_days BETWEEN 1 AND 7)
);

-- 最後の日までに出して、まだ届いていない発注（入荷の日が最後の日より後）も入る。届かなかった発注（その日の入庫は 0）も残る
CREATE TABLE purchase_orders (
  day_date   date     NOT NULL REFERENCES calendar_days,
  store_id   smallint NOT NULL REFERENCES stores,
  product_id integer  NOT NULL REFERENCES products,
  arrives_on date     NOT NULL CHECK (arrives_on > day_date),
  units      integer  NOT NULL CHECK (units > 0),
  PRIMARY KEY (store_id, product_id, arrives_on)
);

CREATE INDEX purchase_orders_arrives_on ON purchase_orders (arrives_on);

COMMENT ON TABLE lead_times IS '入荷までの日数';
COMMENT ON COLUMN lead_times.product_id IS '商品';
COMMENT ON COLUMN lead_times.lead_days IS '発注した日から、入荷の日までの日数';
COMMENT ON TABLE purchase_orders IS '発注';
COMMENT ON COLUMN purchase_orders.day_date IS '発注日（その日の終わりに出す）';
COMMENT ON COLUMN purchase_orders.store_id IS '店舗';
COMMENT ON COLUMN purchase_orders.product_id IS '商品';
COMMENT ON COLUMN purchase_orders.arrives_on IS '入荷の日（その日の朝に届く）';
COMMENT ON COLUMN purchase_orders.units IS '発注の数';
