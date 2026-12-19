// Package bigquery は、分析用の置き場（BigQuery）に、表の 1 か月分を CSV で載せる。型と規則は、親の warehouse にある。
package bigquery

import (
	"context"
	"errors"
	"fmt"
	"io"

	bq "cloud.google.com/go/bigquery"

	"storechat/internal/warehouse"
)

// shape は、写す表の、BigQuery での形。
type shape struct {
	schema     bq.Schema // 列（順も）。postgres の Source が書く CSV と同じにする
	dateColumn string    // 月ごとに区切る日付の列。一覧の表（丸ごと載せる表）は空
}

var shapes = map[string]shape{
	"sales_daily": {
		schema: bq.Schema{
			{Name: "day_date", Type: bq.DateFieldType, Required: true},
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "product_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "units", Type: bq.IntegerFieldType, Required: true},
			{Name: "price", Type: bq.IntegerFieldType, Required: true},
			{Name: "sales_amount", Type: bq.IntegerFieldType, Required: true},
			{Name: "on_promotion", Type: bq.BooleanFieldType, Required: true},
		},
		dateColumn: "day_date",
	},
	"inventory_daily": {
		schema: bq.Schema{
			{Name: "day_date", Type: bq.DateFieldType, Required: true},
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "product_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "stock_end", Type: bq.IntegerFieldType, Required: true},
			{Name: "received", Type: bq.IntegerFieldType, Required: true},
			{Name: "stocked_out", Type: bq.BooleanFieldType, Required: true},
		},
		dateColumn: "day_date",
	},
	"store_daily": {
		schema: bq.Schema{
			{Name: "day_date", Type: bq.DateFieldType, Required: true},
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "customers", Type: bq.IntegerFieldType, Required: true},
		},
		dateColumn: "day_date",
	},
	"hourly_sales": {
		schema: bq.Schema{
			{Name: "day_date", Type: bq.DateFieldType, Required: true},
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "hour", Type: bq.IntegerFieldType, Required: true},
			{Name: "sales_amount", Type: bq.IntegerFieldType, Required: true},
		},
		dateColumn: "day_date",
	},
	"member_visits": {
		schema: bq.Schema{
			{Name: "visit_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "member_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "day_date", Type: bq.DateFieldType, Required: true},
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "amount", Type: bq.IntegerFieldType, Required: true},
		},
		dateColumn: "day_date",
	},
	"stores": {
		schema: bq.Schema{
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "store_name", Type: bq.StringFieldType, Required: true},
			{Name: "region_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "location_type", Type: bq.StringFieldType, Required: true},
		},
	},
	"products": {
		schema: bq.Schema{
			{Name: "product_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "product_name", Type: bq.StringFieldType, Required: true},
			{Name: "category_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "base_price", Type: bq.IntegerFieldType, Required: true},
		},
	},
	"categories": {
		schema: bq.Schema{
			{Name: "category_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "category_name", Type: bq.StringFieldType, Required: true},
		},
	},
	"regions": {
		schema: bq.Schema{
			{Name: "region_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "region_name", Type: bq.StringFieldType, Required: true},
		},
	},
	"members": {
		schema: bq.Schema{
			{Name: "member_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "registered_on", Type: bq.DateFieldType, Required: true},
		},
	},
}

// Destination は、BigQuery の 1 つのデータセットに、表の 1 か月分か、一覧の表の全部の行を載せる。
type Destination struct {
	client  *bq.Client
	dataset string
}

var _ warehouse.Destination = (*Destination)(nil)

// NewDestination は、client で、dataset（明細のデータセット）に載せる。
func NewDestination(client *bq.Client, dataset string) *Destination {
	return &Destination{client: client, dataset: dataset}
}

// ReplaceMonth は、表のその月の区切り（例: sales_daily$202609）を、csv で置き換え、載った行数を返す。
// 表が無ければ、月ごとの区切りつきで作る。ほかの月の区切りには触れない。
func (d *Destination) ReplaceMonth(ctx context.Context, table warehouse.Table, month warehouse.Month, csv io.Reader) (int64, error) {
	shape, ok := shapes[table.Name]
	if !ok {
		return 0, fmt.Errorf("載せられない表です: %q", table.Name)
	}
	if err := d.ensureTable(ctx, table.Name, shape); err != nil {
		return 0, err
	}
	return d.load(ctx, table.Name+"$"+month.Partition(), shape, csv)
}

// ReplaceAll は、一覧の表を、csv で丸ごと置き換え、載った行数を返す。
// 表が無ければ、区切りなしで作る。月ごとの表と、知らない表は断る。
func (d *Destination) ReplaceAll(ctx context.Context, table warehouse.Table, csv io.Reader) (int64, error) {
	shape, ok := shapes[table.Name]
	if !ok || shape.dateColumn != "" {
		return 0, fmt.Errorf("丸ごと載せられない表です: %q", table.Name)
	}
	if err := d.ensureTable(ctx, table.Name, shape); err != nil {
		return 0, err
	}
	return d.load(ctx, table.Name, shape, csv)
}

// load は、target（表の名前か、月の区切りつきの名前）を、csv で置き換え、載った行数を返す。
// 表は、呼ぶ前に作ってある。
func (d *Destination) load(ctx context.Context, target string, shape shape, csv io.Reader) (int64, error) {
	source := bq.NewReaderSource(csv)
	source.Schema = shape.schema
	return runLoad(ctx, d.client.Dataset(d.dataset).Table(target).LoaderFrom(source))
}

// runLoad は、読み込みのジョブを流し、載った行数を返す。行き先の表（か、月の区切り）だけを置き換える。
func runLoad(ctx context.Context, loader *bq.Loader) (int64, error) {
	loader.WriteDisposition = bq.WriteTruncate // 行き先だけを置き換える（月の区切りなら、その月だけ）。流し直すと同じ結果になる
	loader.CreateDisposition = bq.CreateNever  // 表は、呼ぶ前に作ってある
	job, err := loader.Run(ctx)
	if err != nil {
		return 0, fmt.Errorf("読み込みを始められません: %w", err)
	}
	status, err := job.Wait(ctx)
	if err != nil {
		return 0, fmt.Errorf("読み込みの結果を確かめられません: %w", err)
	}
	if err := status.Err(); err != nil {
		return 0, fmt.Errorf("読み込みが失敗しました: %w", err)
	}
	loaded, ok := status.Statistics.Details.(*bq.LoadStatistics)
	if !ok {
		return 0, errors.New("読み込みの結果に、載った行数がありません")
	}
	return loaded.OutputRows, nil
}

// ensureTable は、表が無ければ作る。日付の列があれば、月ごとに区切る。もうあれば、何もしない。
func (d *Destination) ensureTable(ctx context.Context, name string, shape shape) error {
	return ensureTable(ctx, d.client, d.dataset, name, shape.schema, shape.dateColumn)
}
