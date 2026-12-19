package bigquery

import (
	"context"
	"fmt"

	bq "cloud.google.com/go/bigquery"

	"storechat/internal/warehouse"
)

// Loader は、置き場（Cloud Storage）の CSV を、システムごとのデータセットの表に、load job で載せる
// （docs/adr/0046-source-systems.md）。
type Loader struct{ client *bq.Client }

var _ warehouse.FileLoader = (*Loader)(nil)

// NewLoader は、client で載せる。
func NewLoader(client *bq.Client) *Loader { return &Loader{client: client} }

// LoadFile は、location（gs://…）の CSV で、表のその月の区切り（一覧の表は、表の全部）を置き換え、載った行数を返す。
// CSV の見出しの 1 行は飛ばす。表が無ければ作る（月ごとの表は、月の区切りつき）。
func (l *Loader) LoadFile(ctx context.Context, table warehouse.Table, month warehouse.Month, location string) (int64, error) {
	shape, ok := shapes[table.Name]
	if !ok {
		return 0, fmt.Errorf("載せられない表です: %q", table.Name)
	}
	if err := ensureTable(ctx, l.client, table.Dataset(), table.Name, shape.schema, shape.dateColumn); err != nil {
		return 0, err
	}
	target := table.Name
	if !table.Whole {
		target += "$" + month.Partition()
	}
	source := bq.NewGCSReference(location)
	source.SourceFormat = bq.CSV
	source.SkipLeadingRows = 1
	source.Schema = shape.schema
	loader := l.client.Dataset(table.Dataset()).Table(target).LoaderFrom(source)
	return runLoad(ctx, loader)
}
