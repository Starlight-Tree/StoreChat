// Package bigquery は、分析用の置き場（BigQuery）に載せ、集計し、読み、数える。型と規則は、親の warehouse にある。
package bigquery

import (
	"context"
	"errors"
	"fmt"

	bq "cloud.google.com/go/bigquery"
)

// shape は、表の、BigQuery での形。
type shape struct {
	schema     bq.Schema // 列（順も）。置き場のファイルと同じにする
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
	"delivery_schedules": {
		schema: bq.Schema{
			{Name: "store_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "category_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "day_of_week", Type: bq.IntegerFieldType, Required: true},
		},
	},
	"weather_daily": {
		schema: bq.Schema{
			{Name: "day_date", Type: bq.DateFieldType, Required: true},
			{Name: "region_id", Type: bq.IntegerFieldType, Required: true},
			{Name: "mean_temp_tenths", Type: bq.IntegerFieldType, Required: true},
			{Name: "normal_temp_tenths", Type: bq.IntegerFieldType, Required: true},
		},
		dateColumn: "day_date",
	},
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
