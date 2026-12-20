package bigquery

import (
	"context"
	"fmt"
	"io"
	"strings"

	bq "cloud.google.com/go/bigquery"

	"storechat/internal/warehouse"
)

// QueryDetail は、Datastream が写した明細と一覧を、アプリの DB に配るために、問い合わせで読む
// （docs/adr/0047-source-databases-cdc.md）。写した表は月で区切られず、管理の列が増えるので、区切りを直接読む Detail は使えない。
type QueryDetail struct {
	client *bq.Client
	limit  int64 // 問い合わせ 1 本が読んでよい量
}

var _ warehouse.Source = (*QueryDetail)(nil)

// NewQueryDetail は、client で読む。問い合わせには、limit バイトの課金の上限を付ける。
func NewQueryDetail(client *bq.Client, limit int64) *QueryDetail {
	return &QueryDetail{client: client, limit: limit}
}

// ReadMonth は、表のその月の行を、決めた列の順の、見出しなしの CSV にして w に書き、行数を返す。
func (d *QueryDetail) ReadMonth(ctx context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	if table.Whole {
		return 0, fmt.Errorf("月で分けない表です: %q", table.Name)
	}
	return d.read(ctx, table, monthParameters(month), w)
}

// ReadAll は、一覧の表の全部の行を、同じ形の CSV にして w に書き、行数を返す。
func (d *QueryDetail) ReadAll(ctx context.Context, table warehouse.Table, w io.Writer) (int64, error) {
	if !table.Whole {
		return 0, fmt.Errorf("丸ごと読めない表です: %q", table.Name)
	}
	return d.read(ctx, table, nil, w)
}

// read は、表の列を、決めた順に問い合わせる。表と列の名前は、固定の一覧のものだけ（利用者の入力は入らない）。
func (d *QueryDetail) read(ctx context.Context, table warehouse.Table, params []bq.QueryParameter, w io.Writer) (int64, error) {
	shape, ok := shapes[table.Name]
	if !ok {
		return 0, fmt.Errorf("知らない表です: %q", table.Name)
	}
	columns := make([]string, len(shape.schema))
	for i, field := range shape.schema {
		columns[i] = field.Name
	}
	sql := "SELECT " + strings.Join(columns, ", ") + " FROM " + table.Dataset() + "." + table.Name
	if shape.dateColumn != "" {
		sql += " WHERE " + shape.dateColumn + " >= @start AND " + shape.dateColumn + " < @end"
	}
	query := d.client.Query(sql)
	query.Parameters = params
	query.MaxBytesBilled = d.limit
	rows, err := query.Read(ctx)
	if err != nil {
		return 0, fmt.Errorf("明細の問い合わせが失敗しました: %w", err)
	}
	return writeCSV(rows, w)
}
