package warehouse

import (
	"bytes"
	"context"
	"fmt"
	"io"
)

// AggregateReader は、置き場（BigQuery）から、集計の表の 1 か月分を読む。
type AggregateReader interface {
	// ReadAggregate は、集計の表のその月の行を、集計テーブルの列の順の CSV にして w に書き、行数を返す。
	ReadAggregate(ctx context.Context, aggregate Aggregate, month Month, w io.Writer) (int64, error)
}

// AggregateWriter は、DB の集計テーブルを、月の単位で置き換える。
type AggregateWriter interface {
	// ReplaceAggregate は、集計テーブルのその月の行を、csv の行で置き換え、入れた行数を返す。
	ReplaceAggregate(ctx context.Context, aggregate Aggregate, month Month, csv io.Reader) (int64, error)
}

// WriteBackAll は、tasks の集計を、置き場から読んで DB の集計テーブルに戻し、戻した行数の合計を返す。
// 読むのは、同時に workers 個までの goroutine。DB に書くのは 1 本の goroutine で、読み終えた月を、チャネルで受け取って順に書く。
// 読む・書くのどちらかが失敗したら、残りの仕事を新しく始めず、最初の失敗を、集計と月を付けて返す。
// 0 行の月は、集計がまだ流れていないので、DB を変えずに失敗にする。
func WriteBackAll(ctx context.Context, reader AggregateReader, writer AggregateWriter, tasks []AggregateTask, workers int) (int64, error) {
	read := func(ctx context.Context, task AggregateTask) (*bytes.Buffer, int64, error) {
		var csv bytes.Buffer
		rows, err := reader.ReadAggregate(ctx, task.Aggregate, task.Month, &csv)
		if err != nil {
			return nil, 0, fmt.Errorf("%s を読めません: %w", task.label(), err)
		}
		if rows == 0 {
			return nil, 0, fmt.Errorf("%s の集計が 0 行です（集計が、まだ流れていません）", task.label())
		}
		return &csv, rows, nil
	}
	write := func(ctx context.Context, task AggregateTask, csv io.Reader) (int64, error) {
		written, err := writer.ReplaceAggregate(ctx, task.Aggregate, task.Month, csv)
		if err != nil {
			return 0, fmt.Errorf("%s を DB に戻せません: %w", task.label(), err)
		}
		return written, nil
	}
	return relay(ctx, tasks, workers, read, write, AggregateTask.label, "戻した")
}
