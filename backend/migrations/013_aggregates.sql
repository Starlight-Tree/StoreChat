-- 月ごとの集計テーブル（docs/adr/0042-warehouse-batch.md）。BigQuery で集計した結果を戻して、画面が読む。
-- 列と制約は、docs/design.md の DB スキーマ。置くのは足し算できる整数だけで、割り算は読むときにする。

CREATE TABLE agg_store_month (
  year_month         date NOT NULL CHECK (year_month = date_trunc('month', year_month::timestamp)::date),
  store_id           smallint NOT NULL REFERENCES stores,
  sales_amount       bigint NOT NULL CHECK (sales_amount >= 0),
  units              bigint NOT NULL CHECK (units >= 0),
  customers          bigint NOT NULL CHECK (customers >= 0),
  month_end_stock    bigint NOT NULL CHECK (month_end_stock >= 0),
  received           bigint NOT NULL CHECK (received >= 0),
  stockout_item_days integer NOT NULL CHECK (stockout_item_days >= 0),
  item_days          integer NOT NULL CHECK (item_days >= 0),
  stock_day_sum      bigint NOT NULL CHECK (stock_day_sum >= 0),
  stock_days         smallint NOT NULL CHECK (stock_days >= 0),
  visits             integer NOT NULL CHECK (visits >= 0),
  visiting_members   integer NOT NULL CHECK (visiting_members >= 0),
  repeat_members     integer NOT NULL CHECK (repeat_members >= 0),
  member_amount      bigint NOT NULL CHECK (member_amount >= 0),
  PRIMARY KEY (year_month, store_id)
);

CREATE TABLE agg_product_month (
  year_month       date NOT NULL CHECK (year_month = date_trunc('month', year_month::timestamp)::date),
  product_id       integer NOT NULL REFERENCES products,
  sales_amount     bigint NOT NULL CHECK (sales_amount >= 0),
  units            bigint NOT NULL CHECK (units >= 0),
  stockout_days    integer NOT NULL CHECK (stockout_days >= 0),
  item_days        integer NOT NULL CHECK (item_days >= 0),
  sales_rank       integer NOT NULL CHECK (sales_rank >= 1),
  cumulative_sales bigint NOT NULL CHECK (cumulative_sales >= 0),
  abc_class        text NOT NULL CHECK (abc_class IN ('A', 'B', 'C')),
  PRIMARY KEY (year_month, product_id)
);

CREATE TABLE agg_store_product_month (
  year_month       date NOT NULL CHECK (year_month = date_trunc('month', year_month::timestamp)::date),
  store_id         smallint NOT NULL REFERENCES stores,
  product_id       integer NOT NULL REFERENCES products,
  sales_amount     bigint NOT NULL CHECK (sales_amount >= 0),
  units            bigint NOT NULL CHECK (units >= 0),
  stockout_days    integer NOT NULL CHECK (stockout_days >= 0),
  item_days        integer NOT NULL CHECK (item_days >= 0),
  sales_rank       integer NOT NULL CHECK (sales_rank >= 1),
  cumulative_sales bigint NOT NULL CHECK (cumulative_sales >= 0),
  abc_class        text NOT NULL CHECK (abc_class IN ('A', 'B', 'C')),
  PRIMARY KEY (year_month, store_id, product_id)
);

CREATE TABLE agg_store_hour_month (
  year_month   date NOT NULL CHECK (year_month = date_trunc('month', year_month::timestamp)::date),
  store_id     smallint NOT NULL REFERENCES stores,
  hour         smallint NOT NULL CHECK (hour BETWEEN 8 AND 21),
  sales_amount bigint NOT NULL CHECK (sales_amount >= 0),
  PRIMARY KEY (year_month, store_id, hour)
);
