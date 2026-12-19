package bigquery

import (
	"context"
	"fmt"
	"io"
	"strconv"

	bq "cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"

	"storechat/internal/warehouse"
)

// ReadAggregate は、集計の表のその月の区切り（例: agg_store_month$202609）の行を、問い合わせなしで読み（課金されない）、
// 列の順のままの、見出しなしの CSV にして w に書き、行数を返す。行がない月は、0 行で成功にする。
func (a *Aggregator) ReadAggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	if _, ok := aggregateShapes[aggregate.Name]; !ok {
		return 0, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	return writeCSV(a.client.Dataset(a.mart).Table(aggregate.Name+"$"+month.Partition()).Read(ctx), w)
}

// csvText は、BigQuery の値を、DB に入れる CSV の文字にする。表にある型（日付・整数・真偽・文字）だけを受け付ける。
func csvText(value bq.Value) (string, error) {
	switch v := value.(type) {
	case civil.Date:
		return v.String(), nil // 2026-09-01
	case int64:
		return strconv.FormatInt(v, 10), nil
	case string:
		return v, nil
	case bool:
		return strconv.FormatBool(v), nil
	default:
		return "", fmt.Errorf("CSV にできない値です: %T", value)
	}
}
