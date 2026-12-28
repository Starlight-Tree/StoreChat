-- 行事の日と、行事の時期だけ扱う商品（docs/adr/0079-event-order-deadline.md）。在庫のシステムの表で、日次の集計が元の DB から配る
-- （どちらも、配られた分で丸ごと入れ替える）。行事の発注の期限を出すのに読む。

-- データの最後の日より先の行事も入るので、暦の表（calendar_days）は指さない
CREATE TABLE event_dates (
  event_id   smallint NOT NULL,
  event_date date     NOT NULL,
  event_name text     NOT NULL,
  PRIMARY KEY (event_id, event_date)
);

CREATE TABLE event_products (
  product_id   integer  PRIMARY KEY REFERENCES products,
  event_id     smallint NOT NULL,
  sells_before smallint NOT NULL CHECK (sells_before >= 0),
  sells_after  smallint NOT NULL CHECK (sells_after >= 0)
);

COMMENT ON TABLE event_dates IS '行事の日';
COMMENT ON COLUMN event_dates.event_id IS '行事の番号';
COMMENT ON COLUMN event_dates.event_date IS '行事の日（いちばん売れる日）';
COMMENT ON COLUMN event_dates.event_name IS '行事の名前';
COMMENT ON TABLE event_products IS '行事の時期だけ扱う商品';
COMMENT ON COLUMN event_products.product_id IS '商品';
COMMENT ON COLUMN event_products.event_id IS '行事の番号';
COMMENT ON COLUMN event_products.sells_before IS '行事の日の何日前から扱うか';
COMMENT ON COLUMN event_products.sells_after IS '行事の日の何日後まで扱うか';
