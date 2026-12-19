package warehouse

import (
	"context"
	"fmt"
	"sync/atomic"
)

// FileLoader は、置き場のデータのファイルを、分析用の置き場（BigQuery）の表に載せる。
type FileLoader interface {
	// LoadFile は、location のファイルで、表のその月の分（一覧の表は、表の全部）を置き換え、載った行数を返す。
	LoadFile(ctx context.Context, table Table, month Month, location string) (int64, error)
}

// label は、エラーに付ける、仕事の呼び名（「表 月」。一覧の表は、表だけ）。
func (t Task) label() string {
	if t.Table.Whole {
		return t.Table.Name
	}
	return t.Table.Name + " " + t.Month.String()
}

// LoadAll は、tasks のファイルを、同時に workers 個までの goroutine で載せ、載った行数の合計を返す。
// ファイルの中身は運ばず、置き場の場所を載せる側に渡す。載った行数が送り状の件数と違うときは、失敗にする。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を、表と月を付けて返す。
func LoadAll(ctx context.Context, landing Landing, loader FileLoader, tasks []Task, workers int) (int64, error) {
	var total atomic.Int64
	err := forEach(ctx, tasks, workers, func(ctx context.Context, task Task) error {
		manifest, err := landing.Manifest(ctx, task.Table, task.Month)
		if err != nil {
			return fmt.Errorf("%s を載せられません: %w", task.label(), err)
		}
		rows, err := loader.LoadFile(ctx, task.Table, task.Month, landing.Location(task.Table, task.Month))
		if err != nil {
			return fmt.Errorf("%s を載せられません: %w", task.label(), err)
		}
		if rows != manifest.Rows {
			return fmt.Errorf("%s の行数が合いません（送り状 %d 件、載った %d 行）", task.label(), manifest.Rows, rows)
		}
		total.Add(rows)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total.Load(), nil
}
