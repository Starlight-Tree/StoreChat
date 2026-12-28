package postgres

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// directQueries は、集計を DB の明細から直接計算する SELECT。列は、集計テーブルの列の順。順は、キーの昇順。
// %[1]s は月の最初の日、%[2]s は次の月の最初の日（COPY には値を渡せないので、time から作った日付の文字だけを入れる）。
var directQueries = map[string]string{
	"agg_store_month": `
		SELECT '%[1]s', s.store_id,
		       coalesce(sa.sales_amount, 0), coalesce(sa.units, 0), coalesce(sd.customers, 0),
		       coalesce(iv.month_end_stock, 0), coalesce(iv.received, 0), coalesce(iv.stockout_item_days, 0),
		       coalesce(iv.item_days, 0), coalesce(iv.stock_day_sum, 0), coalesce(iv.stock_days, 0),
		       coalesce(mv.visits, 0), coalesce(mv.visiting_members, 0), coalesce(mv.repeat_members, 0), coalesce(mv.member_amount, 0)
		FROM stores s
		LEFT JOIN (SELECT store_id, sum(sales_amount) AS sales_amount, sum(units) AS units
		           FROM sales_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id) sa USING (store_id)
		LEFT JOIN (SELECT store_id, sum(customers) AS customers
		           FROM store_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id) sd USING (store_id)
		LEFT JOIN (SELECT store_id,
		                  sum(stock_end) FILTER (WHERE day_date = last_day) AS month_end_stock, -- 記録がある最後の日の在庫
		                  sum(received) AS received,
		                  count(*) FILTER (WHERE stocked_out) AS stockout_item_days,
		                  count(*) AS item_days,
		                  sum(stock_end) AS stock_day_sum,
		                  count(DISTINCT day_date) AS stock_days
		           FROM (SELECT *, max(day_date) OVER (PARTITION BY store_id) AS last_day
		                 FROM inventory_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s') i
		           GROUP BY store_id) iv USING (store_id)
		LEFT JOIN (SELECT store_id, sum(n) AS visits, count(*) AS visiting_members,
		                  count(*) FILTER (WHERE n >= 2) AS repeat_members, sum(total) AS member_amount
		           FROM (SELECT store_id, member_id, count(*) AS n, sum(amount) AS total -- 会員ごと（同じ人は 1 人）
		                 FROM member_visits WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id, member_id) m
		           GROUP BY store_id) mv USING (store_id)
		ORDER BY s.store_id`,
	// 商品 × 月。順位は売上の大きい順（同じ売上は商品 ID の小さい順）。ABC は、累計が全体の 70% 以下が A、90% 以下が B、残りが C。売上が 0 は C。
	// 行事の時期だけ扱う商品（event_products）は、その月に売上も在庫も無ければ、行を作らない（docs/adr/0079-event-order-deadline.md）
	"agg_product_month": `
		SELECT '%[1]s', product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales,
		       CASE WHEN sales_amount = 0 THEN 'C'
		            WHEN cumulative_sales * 100 <= total * 70 THEN 'A'
		            WHEN cumulative_sales * 100 <= total * 90 THEN 'B'
		            ELSE 'C' END
		FROM (SELECT p.product_id,
		             coalesce(sa.sales_amount, 0) AS sales_amount, coalesce(sa.units, 0) AS units,
		             coalesce(iv.stockout_days, 0) AS stockout_days, coalesce(iv.item_days, 0) AS item_days,
		             row_number() OVER ranked AS sales_rank,
		             sum(coalesce(sa.sales_amount, 0)) OVER (ranked ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS cumulative_sales,
		             sum(coalesce(sa.sales_amount, 0)) OVER () AS total
		      FROM products p
		      LEFT JOIN (SELECT product_id, sum(sales_amount) AS sales_amount, sum(units) AS units
		                 FROM sales_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY product_id) sa USING (product_id)
		      LEFT JOIN (SELECT product_id, count(*) FILTER (WHERE stocked_out) AS stockout_days, count(*) AS item_days
		                 FROM inventory_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY product_id) iv USING (product_id)
		      WHERE sa.product_id IS NOT NULL OR iv.product_id IS NOT NULL OR p.product_id NOT IN (SELECT product_id FROM event_products)
		      WINDOW ranked AS (ORDER BY coalesce(sa.sales_amount, 0) DESC, p.product_id)) r
		ORDER BY product_id`,
	// 店舗 × 商品 × 月。順位・累計・ABC は、店舗の中で付ける。店舗 × 商品の全部の組が 1 行ある（行事の時期だけ扱う商品は、その月に扱った店舗だけ）
	"agg_store_product_month": `
		SELECT '%[1]s', store_id, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales,
		       CASE WHEN sales_amount = 0 THEN 'C'
		            WHEN cumulative_sales * 100 <= total * 70 THEN 'A'
		            WHEN cumulative_sales * 100 <= total * 90 THEN 'B'
		            ELSE 'C' END
		FROM (SELECT s.store_id, p.product_id,
		             coalesce(sa.sales_amount, 0) AS sales_amount, coalesce(sa.units, 0) AS units,
		             coalesce(iv.stockout_days, 0) AS stockout_days, coalesce(iv.item_days, 0) AS item_days,
		             row_number() OVER ranked AS sales_rank,
		             sum(coalesce(sa.sales_amount, 0)) OVER (ranked ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS cumulative_sales,
		             sum(coalesce(sa.sales_amount, 0)) OVER (PARTITION BY s.store_id) AS total
		      FROM stores s CROSS JOIN products p
		      LEFT JOIN (SELECT store_id, product_id, sum(sales_amount) AS sales_amount, sum(units) AS units
		                 FROM sales_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id, product_id) sa
		             ON sa.store_id = s.store_id AND sa.product_id = p.product_id
		      LEFT JOIN (SELECT store_id, product_id, count(*) FILTER (WHERE stocked_out) AS stockout_days, count(*) AS item_days
		                 FROM inventory_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id, product_id) iv
		             ON iv.store_id = s.store_id AND iv.product_id = p.product_id
		      WHERE sa.product_id IS NOT NULL OR iv.product_id IS NOT NULL OR p.product_id NOT IN (SELECT product_id FROM event_products)
		      WINDOW ranked AS (PARTITION BY s.store_id ORDER BY coalesce(sa.sales_amount, 0) DESC, p.product_id)) r
		ORDER BY store_id, product_id`,
	// 店舗 × 時間帯 × 月。店舗 × 時間（8〜21 時）の全部の組が 1 行ある。売上がない時間帯は 0
	"agg_store_hour_month": `
		SELECT '%[1]s', s.store_id, h.hour, coalesce(sh.sales_amount, 0)
		FROM stores s CROSS JOIN generate_series(8, 21) AS h(hour)
		LEFT JOIN (SELECT store_id, hour, sum(sales_amount) AS sales_amount
		           FROM hourly_sales WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id, hour) sh
		       ON sh.store_id = s.store_id AND sh.hour = h.hour
		ORDER BY s.store_id, h.hour`,
}

// Direct は、DB の明細から、集計を直接計算する。BigQuery で集計して DB に戻した値と突き合わせる、正しい値になる。
type Direct struct{ source *Source }

// NewDirect は、pool の DB の明細から計算する。
func NewDirect(pool *pgxpool.Pool) *Direct { return &Direct{source: NewSource(pool)} }

// Aggregate は、集計のその月の分を、集計テーブルの列の順の、見出しなしの CSV にして w に書き、行数を返す。
// 月の最初の日から、次の月の最初の日の前日までを数える。明細がない店舗も、0 で 1 行ある。
func (d *Direct) Aggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	query, ok := directQueries[aggregate.Name]
	if !ok {
		return 0, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	const date = "2006-01-02"
	query = fmt.Sprintf(query, month.Start().Format(date), month.End().Format(date))
	return d.source.copyTo(ctx, "COPY ("+query+") TO STDOUT WITH (FORMAT csv)", w)
}

var _ warehouse.AggregateReader = (*Direct)(nil)

// ReadAggregate は、Aggregate と同じ。手元では、BigQuery の代わりに、戻す流れの読む側になる（batch local。ADR-0042）。
func (d *Direct) ReadAggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	return d.Aggregate(ctx, aggregate, month, w)
}
