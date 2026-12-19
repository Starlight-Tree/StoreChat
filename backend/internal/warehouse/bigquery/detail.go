package bigquery

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"

	bq "cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"

	"storechat/internal/warehouse"
)

// Detail は、システムごとのデータセットの明細と一覧を、アプリの DB に配るために読む。
// 問い合わせなしで読む（課金されない）。
type Detail struct{ client *bq.Client }

var _ warehouse.Source = (*Detail)(nil)

// NewDetail は、client で読む。
func NewDetail(client *bq.Client) *Detail { return &Detail{client: client} }

// ReadMonth は、表のその月の区切り（例: sales_daily$202609）の行を、列の順のままの、見出しなしの CSV にして w に書き、行数を返す。
func (d *Detail) ReadMonth(ctx context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	if table.Whole {
		return 0, fmt.Errorf("月で分けない表です: %q", table.Name)
	}
	return d.read(ctx, table, table.Name+"$"+month.Partition(), w)
}

// ReadAll は、一覧の表の全部の行を、同じ形の CSV にして w に書き、行数を返す。
func (d *Detail) ReadAll(ctx context.Context, table warehouse.Table, w io.Writer) (int64, error) {
	if !table.Whole {
		return 0, fmt.Errorf("丸ごと読めない表です: %q", table.Name)
	}
	return d.read(ctx, table, table.Name, w)
}

func (d *Detail) read(ctx context.Context, table warehouse.Table, target string, w io.Writer) (int64, error) {
	if _, ok := shapes[table.Name]; !ok {
		return 0, fmt.Errorf("知らない表です: %q", table.Name)
	}
	return writeCSV(d.client.Dataset(table.Dataset()).Table(target).Read(ctx), w)
}

// writeCSV は、読んだ行を、見出しなしの CSV にして w に書き、行数を返す。
func writeCSV(rows *bq.RowIterator, w io.Writer) (int64, error) {
	out := csv.NewWriter(w)
	var count int64
	for {
		var values []bq.Value
		err := rows.Next(&values)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("表を読めません: %w", err)
		}
		record := make([]string, len(values))
		for i, value := range values {
			if record[i], err = csvText(value); err != nil {
				return 0, fmt.Errorf("表の %d 列目: %w", i+1, err)
			}
		}
		if err := out.Write(record); err != nil {
			return 0, err
		}
		count++
	}
	out.Flush()
	return count, out.Error()
}
