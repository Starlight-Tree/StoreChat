package warehouse

import (
	"bytes"
	"context"
	"fmt"
	"io"
)

// Table は、写す表。名前は、DB と BigQuery で同じ。
type Table struct {
	Name   string
	Whole  bool   // 月で区切らず、毎回丸ごと写す表（店舗・商品などの一覧）
	System System // その表を出すシステム
}

// Task は、並行に流す仕事の 1 つの単位。月ごとの表は「表 × 月」、一覧の表は「表」（Month は空）。
type Task struct {
	Table Table
	Month Month
}

// label は、エラーに付ける、仕事の呼び名（「表 月」。一覧の表は、表だけ）。
func (t Task) label() string {
	if t.Table.Whole {
		return t.Table.Name
	}
	return t.Table.Name + " " + t.Month.String()
}

// Source は、写す元（DB）から、1 か月分の行を読む。
type Source interface {
	// ReadMonth は、その月の行を、決めた列の順の CSV にして w に書き、行数を返す。
	ReadMonth(ctx context.Context, table Table, month Month, w io.Writer) (int64, error)
	// ReadAll は、一覧の表の全部の行を、決めた列の順の CSV にして w に書き、行数を返す。
	ReadAll(ctx context.Context, table Table, w io.Writer) (int64, error)
}

// Destination は、写す先（BigQuery）に、1 か月分を載せる。
type Destination interface {
	// ReplaceMonth は、表のその月の分を、csv で置き換え、載った行数を返す。
	ReplaceMonth(ctx context.Context, table Table, month Month, csv io.Reader) (int64, error)
	// ReplaceAll は、一覧の表を、csv で丸ごと置き換え、載った行数を返す。
	ReplaceAll(ctx context.Context, table Table, csv io.Reader) (int64, error)
}

// Export は、1 つの仕事を、Source から読んで Destination に載せ、載った行数を返す。
// 月ごとの表は、その月の分だけ。一覧の表（Whole）は、全部の行で、表を丸ごと置き換える。
// 読み終えてから載せる。読むのが失敗したときに、その月（一覧の表は表）を半端な中身で置き換えないため。
// 失敗は、どの表のどの月かを付けて返す（一覧の表は、表だけ。元の理由は errors.Is・errors.As で辿れる）。
// 読んだ行数と載った行数が違うときも、失敗にする。
func Export(ctx context.Context, source Source, destination Destination, task Task) (int64, error) {
	name := task.Table.Name
	if !task.Table.Whole {
		name += " " + task.Month.String()
	}
	var csv bytes.Buffer
	var read int64
	var err error
	if task.Table.Whole {
		read, err = source.ReadAll(ctx, task.Table, &csv)
	} else {
		read, err = source.ReadMonth(ctx, task.Table, task.Month, &csv)
	}
	if err != nil {
		return 0, fmt.Errorf("%s を読めません: %w", name, err)
	}
	var loaded int64
	if task.Table.Whole {
		loaded, err = destination.ReplaceAll(ctx, task.Table, &csv)
	} else {
		loaded, err = destination.ReplaceMonth(ctx, task.Table, task.Month, &csv)
	}
	if err != nil {
		return 0, fmt.Errorf("%s を載せられません: %w", name, err)
	}
	if loaded != read {
		return loaded, fmt.Errorf("%s の行数が合いません（読んだ %d 行、載った %d 行）", name, read, loaded)
	}
	return loaded, nil
}
