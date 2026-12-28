package bigquery

import (
	"context"
	"fmt"

	bq "cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"

	"storechat/internal/warehouse"
)

// maxBytesBilled は、問い合わせ 1 本が読んでよい量の既定（100 MiB）。月で絞り忘れて、売上の全期間（約 107 MB）を読むと、課金されずに止まる。
// 写した表は月で区切られず、月の問い合わせも全体を読むので、WithLimit で上げる（docs/adr/0047-source-databases-cdc.md）。
const maxBytesBilled = 100 << 20

// aggregateShape は、集計の、BigQuery での形。
type aggregateShape struct {
	schema bq.Schema // 列（順も）。DB の集計テーブルと同じにする
	query  string    // 集計の SQL。月の最初の日 @start と次の月の最初の日 @end は、値で渡す。明細は、システムごとのデータセットから読む
}

func integerColumns(names ...string) bq.Schema {
	schema := make(bq.Schema, len(names))
	for i, name := range names {
		schema[i] = &bq.FieldSchema{Name: name, Type: bq.IntegerFieldType, Required: true}
	}
	return schema
}

// rankedSchema は、商品の売上の順位がある集計の列。年月・キー（keys → product）・売上・販売数・欠品の日数・全部の日・順位・累計・ABC のランク。
func rankedSchema(keys []string, product string) bq.Schema {
	names := append(append(append([]string{}, keys...), product),
		"sales_amount", "units", "stockout_days", "item_days", "sales_rank", "cumulative_sales")
	schema := append(bq.Schema{{Name: "year_month", Type: bq.DateFieldType, Required: true}}, integerColumns(names...)...)
	return append(schema, &bq.FieldSchema{Name: "abc_class", Type: bq.StringFieldType, Required: true})
}

var aggregateShapes = map[string]aggregateShape{
	"agg_store_month": {
		schema: append(
			bq.Schema{{Name: "year_month", Type: bq.DateFieldType, Required: true}},
			integerColumns("store_id", "sales_amount", "units", "customers",
				"month_end_stock", "received", "stockout_item_days", "item_days", "stock_day_sum", "stock_days",
				"visits", "visiting_members", "repeat_members", "member_amount")...),
		// 店舗は、店舗の一覧の全部。売上がない店舗も、0 で 1 行ある
		query: `
			SELECT @start AS year_month, store_id,
			       IFNULL(sa.sales_amount, 0) AS sales_amount, IFNULL(sa.units, 0) AS units, IFNULL(sd.customers, 0) AS customers,
			       IFNULL(iv.month_end_stock, 0) AS month_end_stock, IFNULL(iv.received, 0) AS received,
			       IFNULL(iv.stockout_item_days, 0) AS stockout_item_days, IFNULL(iv.item_days, 0) AS item_days,
			       IFNULL(iv.stock_day_sum, 0) AS stock_day_sum, IFNULL(iv.stock_days, 0) AS stock_days,
			       IFNULL(mv.visits, 0) AS visits, IFNULL(mv.visiting_members, 0) AS visiting_members,
			       IFNULL(mv.repeat_members, 0) AS repeat_members, IFNULL(mv.member_amount, 0) AS member_amount
			FROM storechat_raw_pos.stores AS s
			LEFT JOIN (SELECT store_id, SUM(sales_amount) AS sales_amount, SUM(units) AS units
			           FROM storechat_raw_pos.sales_daily WHERE day_date >= @start AND day_date < @end GROUP BY store_id) AS sa USING (store_id)
			LEFT JOIN (SELECT store_id, SUM(customers) AS customers
			           FROM storechat_raw_pos.store_daily WHERE day_date >= @start AND day_date < @end GROUP BY store_id) AS sd USING (store_id)
			LEFT JOIN (SELECT store_id,
			                  SUM(IF(day_date = last_day, stock_end, 0)) AS month_end_stock, -- 記録がある最後の日の在庫
			                  SUM(received) AS received,
			                  COUNTIF(stocked_out) AS stockout_item_days,
			                  COUNT(*) AS item_days,
			                  SUM(stock_end) AS stock_day_sum,
			                  COUNT(DISTINCT day_date) AS stock_days
			           FROM (SELECT *, MAX(day_date) OVER (PARTITION BY store_id) AS last_day
			                 FROM storechat_raw_inventory.inventory_daily WHERE day_date >= @start AND day_date < @end)
			           GROUP BY store_id) AS iv USING (store_id)
			LEFT JOIN (SELECT store_id, SUM(n) AS visits, COUNT(*) AS visiting_members,
			                  COUNTIF(n >= 2) AS repeat_members, SUM(total) AS member_amount
			           FROM (SELECT store_id, member_id, COUNT(*) AS n, SUM(amount) AS total -- 会員ごと（同じ人は 1 人）
			                 FROM storechat_raw_members.member_visits WHERE day_date >= @start AND day_date < @end GROUP BY store_id, member_id)
			           GROUP BY store_id) AS mv USING (store_id)`,
	},
	"agg_product_month": {
		schema: rankedSchema(nil, "product_id"),
		query: `
			SELECT @start AS year_month, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales,
			       CASE WHEN sales_amount = 0 THEN 'C'
			            WHEN cumulative_sales * 100 <= total * 70 THEN 'A'
			            WHEN cumulative_sales * 100 <= total * 90 THEN 'B'
			            ELSE 'C' END AS abc_class
			FROM (SELECT product_id,
			             IFNULL(sa.sales_amount, 0) AS sales_amount, IFNULL(sa.units, 0) AS units,
			             IFNULL(iv.stockout_days, 0) AS stockout_days, IFNULL(iv.item_days, 0) AS item_days,
			             ROW_NUMBER() OVER (ORDER BY IFNULL(sa.sales_amount, 0) DESC, product_id) AS sales_rank,
			             SUM(IFNULL(sa.sales_amount, 0)) OVER (ORDER BY IFNULL(sa.sales_amount, 0) DESC, product_id
			                                                   ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS cumulative_sales,
			             SUM(IFNULL(sa.sales_amount, 0)) OVER () AS total
			      FROM storechat_raw_pos.products AS p
			      LEFT JOIN (SELECT product_id, SUM(sales_amount) AS sales_amount, SUM(units) AS units
			                 FROM storechat_raw_pos.sales_daily WHERE day_date >= @start AND day_date < @end GROUP BY product_id) AS sa USING (product_id)
			      LEFT JOIN (SELECT product_id, COUNTIF(stocked_out) AS stockout_days, COUNT(*) AS item_days
			                 FROM storechat_raw_inventory.inventory_daily WHERE day_date >= @start AND day_date < @end GROUP BY product_id) AS iv USING (product_id)
			      -- 行事の時期だけ扱う商品は、その月に売上も在庫も無ければ、行を作らない（docs/adr/0079-event-order-deadline.md）
			      WHERE sa.sales_amount IS NOT NULL OR iv.item_days IS NOT NULL
			         OR product_id NOT IN (SELECT product_id FROM storechat_raw_inventory.event_products))`,
	},
	"agg_store_product_month": {
		schema: rankedSchema([]string{"store_id"}, "product_id"),
		query: `
			SELECT @start AS year_month, store_id, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales,
			       CASE WHEN sales_amount = 0 THEN 'C'
			            WHEN cumulative_sales * 100 <= total * 70 THEN 'A'
			            WHEN cumulative_sales * 100 <= total * 90 THEN 'B'
			            ELSE 'C' END AS abc_class
			FROM (SELECT s.store_id AS store_id, p.product_id AS product_id,
			             IFNULL(sa.sales_amount, 0) AS sales_amount, IFNULL(sa.units, 0) AS units,
			             IFNULL(iv.stockout_days, 0) AS stockout_days, IFNULL(iv.item_days, 0) AS item_days,
			             ROW_NUMBER() OVER (PARTITION BY s.store_id ORDER BY IFNULL(sa.sales_amount, 0) DESC, p.product_id) AS sales_rank,
			             SUM(IFNULL(sa.sales_amount, 0)) OVER (PARTITION BY s.store_id ORDER BY IFNULL(sa.sales_amount, 0) DESC, p.product_id
			                                                   ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS cumulative_sales,
			             SUM(IFNULL(sa.sales_amount, 0)) OVER (PARTITION BY s.store_id) AS total
			      FROM storechat_raw_pos.stores AS s CROSS JOIN storechat_raw_pos.products AS p
			      LEFT JOIN (SELECT store_id, product_id, SUM(sales_amount) AS sales_amount, SUM(units) AS units
			                 FROM storechat_raw_pos.sales_daily WHERE day_date >= @start AND day_date < @end GROUP BY store_id, product_id) AS sa
			             ON sa.store_id = s.store_id AND sa.product_id = p.product_id
			      LEFT JOIN (SELECT store_id, product_id, COUNTIF(stocked_out) AS stockout_days, COUNT(*) AS item_days
			                 FROM storechat_raw_inventory.inventory_daily WHERE day_date >= @start AND day_date < @end GROUP BY store_id, product_id) AS iv
			             ON iv.store_id = s.store_id AND iv.product_id = p.product_id
			      WHERE sa.product_id IS NOT NULL OR iv.product_id IS NOT NULL
			         OR p.product_id NOT IN (SELECT product_id FROM storechat_raw_inventory.event_products))`,
	},
	"agg_store_hour_month": {
		schema: append(
			bq.Schema{{Name: "year_month", Type: bq.DateFieldType, Required: true}},
			integerColumns("store_id", "hour", "sales_amount")...),
		query: `
			SELECT @start AS year_month, s.store_id AS store_id, h AS hour, IFNULL(sh.sales_amount, 0) AS sales_amount
			FROM storechat_raw_pos.stores AS s CROSS JOIN UNNEST(GENERATE_ARRAY(8, 21)) AS h
			LEFT JOIN (SELECT store_id, hour, SUM(sales_amount) AS sales_amount
			           FROM storechat_raw_pos.hourly_sales WHERE day_date >= @start AND day_date < @end GROUP BY store_id, hour) AS sh
			       ON sh.store_id = s.store_id AND sh.hour = h`,
	},
}

// Aggregator は、BigQuery の中で集計の SQL を流し、結果で集計のデータセットの月の区切りを置き換える。
type Aggregator struct {
	client *bq.Client
	mart   string // 集計のデータセット（結果を置く先）
	limit  int64  // 問い合わせ 1 本が読んでよい量
}

var _ warehouse.Aggregator = (*Aggregator)(nil)
var _ warehouse.AggregateReader = (*Aggregator)(nil)

// NewAggregator は、client で集計して、mart（集計のデータセット）に置く。
func NewAggregator(client *bq.Client, mart string) *Aggregator {
	return &Aggregator{client: client, mart: mart, limit: maxBytesBilled}
}

// WithLimit は、課金の上限を limit バイトにする。
func (a *Aggregator) WithLimit(limit int64) *Aggregator {
	a.limit = limit
	return a
}

// Aggregate は、集計のその月の分を流し、結果で、集計の表の月の区切り（例: agg_store_month$202609）を置き換える。
// 表が無ければ、年月で月ごとに区切って作る。ほかの月の区切りには触れない。流し直すと、同じ結果になる。
// 問い合わせには課金の上限を付け、超えるときは、課金されずに失敗する。失敗は、BigQuery の理由を付けて返す。
func (a *Aggregator) Aggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month) error {
	shape, ok := aggregateShapes[aggregate.Name]
	if !ok {
		return fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	if err := ensureTable(ctx, a.client, a.mart, aggregate.Name, shape.schema, "year_month"); err != nil {
		return err
	}
	query := a.client.Query(shape.query)
	query.Parameters = []bq.QueryParameter{
		{Name: "start", Value: civil.DateOf(month.Start())},
		{Name: "end", Value: civil.DateOf(month.End())},
	}
	query.Dst = a.client.Dataset(a.mart).Table(aggregate.Name + "$" + month.Partition())
	query.WriteDisposition = bq.WriteTruncate // その月の区切りだけを置き換える。流し直すと同じ結果になる
	query.CreateDisposition = bq.CreateNever  // 表は、問い合わせの前に作ってある
	query.MaxBytesBilled = a.limit
	job, err := query.Run(ctx)
	if err != nil {
		return fmt.Errorf("集計の問い合わせを始められません: %w", err)
	}
	status, err := job.Wait(ctx)
	if err != nil {
		return fmt.Errorf("集計の問い合わせの結果を確かめられません: %w", err)
	}
	if err := status.Err(); err != nil {
		return fmt.Errorf("集計の問い合わせが失敗しました: %w", err)
	}
	return nil
}
