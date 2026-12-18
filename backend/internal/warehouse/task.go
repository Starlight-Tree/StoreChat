package warehouse

import (
	"bytes"
	"context"
	"io"
)

// Table は、写す表。名前は、DB と BigQuery で同じ。
type Table struct {
	Name string
}

// Task は、並行に流す仕事の 1 つの単位（表 × 月）。
type Task struct {
	Table Table
	Month Month
}

// Source は、写す元（DB）から、1 か月分の行を読む。
type Source interface {
	// ReadMonth は、その月の行を、決めた列の順の CSV にして w に書き、行数を返す。
	ReadMonth(ctx context.Context, table Table, month Month, w io.Writer) (int64, error)
}

// Destination は、写す先（BigQuery）に、1 か月分を載せる。
type Destination interface {
	// ReplaceMonth は、表のその月の分を、csv で置き換え、載った行数を返す。
	ReplaceMonth(ctx context.Context, table Table, month Month, csv io.Reader) (int64, error)
}

// Export は、1 つの仕事の 1 か月分を、Source から読んで Destination に載せ、載った行数を返す。
// 読み終えてから載せる。読むのが失敗したときに、その月を半端な中身で置き換えないため。
func Export(ctx context.Context, source Source, destination Destination, task Task) (int64, error) {
	var csv bytes.Buffer
	if _, err := source.ReadMonth(ctx, task.Table, task.Month, &csv); err != nil {
		return 0, err
	}
	return destination.ReplaceMonth(ctx, task.Table, task.Month, &csv)
}
