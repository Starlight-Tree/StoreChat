package bigquery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	bq "cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"google.golang.org/api/iterator"

	"storechat/internal/warehouse"
)

// Checker は、BigQuery の中の件数と合計を出して、確認に使う。問い合わせには、課金の上限を付ける。
type Checker struct {
	client *bq.Client
	mart   string // 集計のデータセット
	limit  int64  // 問い合わせ 1 本が読んでよい量
}

var (
	_ warehouse.StoreTotals      = (*Checker)(nil)
	_ warehouse.AggregateChecker = (*Checker)(nil)
)

// NewChecker は、client で確かめる。mart は、集計のデータセット。
func NewChecker(client *bq.Client, mart string) *Checker {
	return &Checker{client: client, mart: mart, limit: maxBytesBilled}
}

// WithLimit は、課金の上限を limit バイトにする。
func (c *Checker) WithLimit(limit int64) *Checker {
	c.limit = limit
	return c
}

// Totals は、システムのデータセットの表の、その月の行（一覧の表は、全部の行）の件数と、決めた列の合計を返す。
func (c *Checker) Totals(ctx context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	if _, ok := shapes[table.Name]; !ok {
		return warehouse.Manifest{}, fmt.Errorf("知らない表です: %q", table.Name)
	}
	var where string
	var params []bq.QueryParameter
	if !table.Whole {
		where = " WHERE day_date >= @start AND day_date < @end"
		params = monthParameters(month)
	}
	return c.totals(ctx, table.Dataset()+"."+table.Name+where, table.Sums(), params)
}

// AggregateTotals は、集計の表のその月の行の件数と、足し算できる列の合計を返す。
func (c *Checker) AggregateTotals(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month) (warehouse.Manifest, error) {
	if _, ok := aggregateShapes[aggregate.Name]; !ok {
		return warehouse.Manifest{}, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	params := monthParameters(month)[:1] // 集計の表は、月の最初の日で選ぶ
	return c.totals(ctx, c.mart+"."+aggregate.Name+" WHERE year_month = @start", aggregate.Sums(), params)
}

// totals は、from（表と条件）の件数と、columns の合計を出す。表と列の名前は、固定の一覧のものだけ（利用者の入力は入らない）。
func (c *Checker) totals(ctx context.Context, from string, sums []string, params []bq.QueryParameter) (warehouse.Manifest, error) {
	sql := strings.Builder{}
	sql.WriteString("SELECT COUNT(*) AS row_count")
	for _, column := range sums {
		fmt.Fprintf(&sql, ", IFNULL(SUM(%s), 0) AS %s", column, column)
	}
	sql.WriteString(" FROM " + from)

	columns, values, err := c.row(ctx, sql.String(), params)
	if err != nil {
		return warehouse.Manifest{}, err
	}
	var totals warehouse.Manifest
	for i, column := range columns {
		if column == "row_count" {
			totals.Rows = values[i]
			continue
		}
		if totals.Sums == nil {
			totals.Sums = map[string]int64{}
		}
		totals.Sums[column] = values[i]
	}
	return totals, nil
}

// aggregateSum は、集計の表の足し算できる列と、その元になる明細の表と列。
type aggregateSum struct{ column, table, detail string }

// aggregateCheck は、集計の確かめ方。keys は、行を見分ける列。
type aggregateCheck struct {
	keys []string
	sums []aggregateSum
}

var productSums = []aggregateSum{{"sales_amount", "sales_daily", "sales_amount"}, {"units", "sales_daily", "units"}}

var aggregateChecks = map[string]aggregateCheck{
	"agg_store_month": {[]string{"store_id"}, []aggregateSum{
		{"sales_amount", "sales_daily", "sales_amount"}, {"units", "sales_daily", "units"},
		{"customers", "store_daily", "customers"}, {"received", "inventory_daily", "received"},
		{"member_amount", "member_visits", "amount"},
	}},
	"agg_product_month":       {[]string{"product_id"}, productSums},
	"agg_store_product_month": {[]string{"store_id", "product_id"}, productSums},
	"agg_store_hour_month":    {[]string{"store_id", "hour"}, []aggregateSum{{"sales_amount", "hourly_sales", "sales_amount"}}},
}

// CheckAggregate は、集計の表のその月の分を、明細と比べる。足し算できる列の合計の差、キーが重なる組、
// 明細にあるのに集計に無い店舗（店舗で分ける集計だけ）を、1 回の問い合わせで数え、0 でないものを返す。
func (c *Checker) CheckAggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month) ([]string, error) {
	check, ok := aggregateChecks[aggregate.Name]
	if !ok {
		return nil, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	const inMonth = " WHERE day_date >= @start AND day_date < @end"
	mart := c.mart + "." + aggregate.Name
	var columns, stores []string
	for _, sum := range check.sums {
		table, err := warehouse.ParseTable(sum.table)
		if err != nil {
			return nil, err
		}
		detail := table.Dataset() + "." + table.Name
		columns = append(columns, fmt.Sprintf(
			"(SELECT IFNULL(SUM(%s), 0) FROM %s WHERE year_month = @start) - (SELECT IFNULL(SUM(%s), 0) FROM %s%s) AS %s",
			sum.column, mart, sum.detail, detail, inMonth, sum.column))
		if from := "SELECT store_id FROM " + detail + inMonth; !slices.Contains(stores, from) {
			stores = append(stores, from)
		}
	}
	columns = append(columns, fmt.Sprintf(
		"(SELECT COUNT(*) FROM (SELECT 1 FROM %s WHERE year_month = @start GROUP BY %s HAVING COUNT(*) > 1)) AS duplicate_keys",
		mart, strings.Join(check.keys, ", ")))
	if slices.Contains(check.keys, "store_id") {
		columns = append(columns, fmt.Sprintf(
			"(SELECT COUNT(*) FROM ((%s) EXCEPT DISTINCT SELECT store_id FROM %s WHERE year_month = @start)) AS missing_stores",
			strings.Join(stores, " UNION DISTINCT "), mart))
	}

	names, values, err := c.row(ctx, "SELECT "+strings.Join(columns, ",\n"), monthParameters(month))
	if err != nil {
		return nil, err
	}
	var items []string
	for i, name := range names {
		switch {
		case values[i] == 0:
		case name == "duplicate_keys":
			items = append(items, fmt.Sprintf("キーが重なる組 %d", values[i]))
		case name == "missing_stores":
			items = append(items, fmt.Sprintf("集計に無い店舗 %d", values[i]))
		default:
			items = append(items, fmt.Sprintf("%s（明細との差 %d）", name, values[i]))
		}
	}
	return items, nil
}

// monthParameters は、月の最初の日 @start と、次の月の最初の日 @end。SQL の文字に埋めず、値で渡す。
func monthParameters(month warehouse.Month) []bq.QueryParameter {
	return []bq.QueryParameter{
		{Name: "start", Value: civil.DateOf(month.Start())},
		{Name: "end", Value: civil.DateOf(month.End())},
	}
}

// row は、整数だけの 1 行を返す問い合わせを流し、列の名前と値を返す。
func (c *Checker) row(ctx context.Context, sql string, params []bq.QueryParameter) ([]string, []int64, error) {
	query := c.client.Query(sql)
	query.Parameters = params
	query.MaxBytesBilled = c.limit
	rows, err := query.Read(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("確認の問い合わせが失敗しました: %w", err)
	}
	var record []bq.Value
	if err := rows.Next(&record); err != nil {
		if errors.Is(err, iterator.Done) {
			err = errors.New("結果がありません")
		}
		return nil, nil, fmt.Errorf("確認の問い合わせの結果を読めません: %w", err)
	}
	columns := make([]string, len(rows.Schema))
	values := make([]int64, len(rows.Schema))
	for i, field := range rows.Schema {
		value, ok := record[i].(int64)
		if !ok {
			return nil, nil, fmt.Errorf("確認の問い合わせの %s が、整数ではありません", field.Name)
		}
		columns[i], values[i] = field.Name, value
	}
	return columns, values, nil
}
