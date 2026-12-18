// Package bigquery は、分析用の置き場（BigQuery）に、表の 1 か月分を CSV で載せる。型と規則は、親の warehouse にある。
package bigquery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	bq "cloud.google.com/go/bigquery"
	"google.golang.org/api/googleapi"

	"storechat/internal/warehouse"
)

// shape は、写す表の、BigQuery での形。
type shape struct {
	schema     bq.Schema // 列（順も）。postgres の Source が書く CSV と同じにする
	dateColumn string    // 月ごとに区切る日付の列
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
}

// Destination は、BigQuery の 1 つのデータセットに、表の 1 か月分を載せる。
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

	source := bq.NewReaderSource(csv)
	source.Schema = shape.schema
	loader := d.client.Dataset(d.dataset).Table(table.Name + "$" + month.Partition()).LoaderFrom(source)
	loader.WriteDisposition = bq.WriteTruncate // その月の区切りだけを置き換える。流し直すと同じ結果になる
	loader.CreateDisposition = bq.CreateNever  // 表は、上で月の区切りつきで作ってある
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

// ensureTable は、表が無ければ、日付の列で月ごとに区切って作る。もうあれば、何もしない。
// 同じ表を、いくつもの仕事が同時に作ろうとしても、先の 1 つだけが作り、残りは「もうある」で済む。
func (d *Destination) ensureTable(ctx context.Context, name string, shape shape) error {
	err := d.client.Dataset(d.dataset).Table(name).Create(ctx, &bq.TableMetadata{
		Schema:           shape.schema,
		TimePartitioning: &bq.TimePartitioning{Type: bq.MonthPartitioningType, Field: shape.dateColumn},
	})
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) && apiErr.Code == http.StatusConflict {
		return nil
	}
	if err != nil {
		return fmt.Errorf("表を作れません: %w", err)
	}
	return nil
}
