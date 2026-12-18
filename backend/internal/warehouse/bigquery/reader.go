package bigquery

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"

	bq "cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"google.golang.org/api/iterator"

	"storechat/internal/warehouse"
)

// ReadAggregate は、集計の表のその月の区切り（例: agg_store_month$202609）の行を、問い合わせなしで読み（課金されない）、
// 列の順のままの、見出しなしの CSV にして w に書き、行数を返す。行がない月は、0 行で成功にする。
func (a *Aggregator) ReadAggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	if _, ok := aggregateShapes[aggregate.Name]; !ok {
		return 0, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	rows := a.client.Dataset(a.mart).Table(aggregate.Name + "$" + month.Partition()).Read(ctx)
	out := csv.NewWriter(w)
	var count int64
	for {
		var values []bq.Value
		err := rows.Next(&values)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("集計の表を読めません: %w", err)
		}
		record := make([]string, len(values))
		for i, value := range values {
			if record[i], err = csvText(value); err != nil {
				return 0, fmt.Errorf("集計の表の %d 列目: %w", i+1, err)
			}
		}
		if err := out.Write(record); err != nil {
			return 0, err
		}
		count++
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return 0, err
	}
	return count, nil
}

// csvText は、BigQuery の値を、DB に戻す CSV の文字にする。集計の表にある型（日付・整数・文字）だけを受け付ける。
func csvText(value bq.Value) (string, error) {
	switch v := value.(type) {
	case civil.Date:
		return v.String(), nil // 2026-09-01
	case int64:
		return strconv.FormatInt(v, 10), nil
	case string:
		return v, nil
	default:
		return "", fmt.Errorf("CSV にできない値です: %T", value)
	}
}
