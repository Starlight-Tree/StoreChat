package bigquery

import (
	"context"
	"errors"
	"fmt"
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
}

var _ warehouse.Totaler = (*Checker)(nil)

// NewChecker は、client で確かめる。mart は、集計のデータセット。
func NewChecker(client *bq.Client, mart string) *Checker {
	return &Checker{client: client, mart: mart}
}

// Totals は、システムのデータセットの表の、その月の行（一覧の表は、全部の行）の件数と、決めた列の合計を返す。
func (c *Checker) Totals(ctx context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	if _, ok := shapes[table.Name]; !ok {
		return warehouse.Manifest{}, fmt.Errorf("知らない表です: %q", table.Name)
	}
	// 表と列の名前は、固定の一覧のものだけ。利用者の入力は入らない
	sql := strings.Builder{}
	sql.WriteString("SELECT COUNT(*) AS row_count")
	for _, column := range table.Sums() {
		fmt.Fprintf(&sql, ", IFNULL(SUM(%s), 0) AS %s", column, column)
	}
	fmt.Fprintf(&sql, " FROM %s.%s", table.Dataset(), table.Name)
	var params []bq.QueryParameter
	if !table.Whole {
		sql.WriteString(" WHERE day_date >= @start AND day_date < @end")
		params = monthParameters(month)
	}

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
	query.MaxBytesBilled = maxBytesBilled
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
