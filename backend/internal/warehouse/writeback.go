package warehouse

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"golang.org/x/sync/errgroup"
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

// readAggregate は、読み終えて、DB に書くのを待つ 1 か月分。
type readAggregate struct {
	task AggregateTask
	csv  *bytes.Buffer
	rows int64
}

// WriteBackAll は、tasks の集計を、置き場から読んで DB の集計テーブルに戻し、戻した行数の合計を返す。
// 読むのは、同時に workers 個までの goroutine。DB に書くのは 1 本の goroutine で、読み終えた月を、チャネルで受け取って順に書く。
// 読む・書くのどちらかが失敗したら、残りの仕事を新しく始めず、最初の失敗を、集計と月を付けて返す。
// 0 行の月は、集計がまだ流れていないので、DB を変えずに失敗にする。
func WriteBackAll(ctx context.Context, reader AggregateReader, writer AggregateWriter, tasks []AggregateTask, workers int) (int64, error) {
	if workers < 1 {
		return 0, fmt.Errorf("並行の数は 1 以上にしてください（%d）", workers)
	}
	parent := ctx
	group, ctx := errgroup.WithContext(ctx)
	read := make(chan readAggregate)

	// 書く側。この 1 本だけが、DB に書く
	var total int64
	group.Go(func() error {
		for result := range read {
			name := result.task.Aggregate.Name + " " + result.task.Month.String()
			written, err := writer.ReplaceAggregate(ctx, result.task.Aggregate, result.task.Month, result.csv)
			if err != nil {
				return fmt.Errorf("%s を DB に戻せません: %w", name, err)
			}
			if written != result.rows {
				return fmt.Errorf("%s の行数が合いません（読んだ %d 行、戻した %d 行）", name, result.rows, written)
			}
			total += written
		}
		return nil
	})

	// 読む側。読み終えたら、書く側に渡す。書く側が失敗で止まっていたら、渡さずに終わる（待ったままにしない）
	group.Go(func() error {
		defer close(read)
		return forEach(ctx, tasks, workers, func(ctx context.Context, task AggregateTask) error {
			name := task.Aggregate.Name + " " + task.Month.String()
			var csv bytes.Buffer
			rows, err := reader.ReadAggregate(ctx, task.Aggregate, task.Month, &csv)
			if err != nil {
				return fmt.Errorf("%s を読めません: %w", name, err)
			}
			if rows == 0 {
				return fmt.Errorf("%s の集計が 0 行です（集計が、まだ流れていません）", name)
			}
			select {
			case read <- readAggregate{task: task, csv: &csv, rows: rows}:
			case <-ctx.Done():
			}
			return nil
		})
	})

	if err := group.Wait(); err != nil {
		return 0, err
	}
	if err := parent.Err(); err != nil {
		return 0, err // 呼んだ側に取り消されて、一部の仕事を流さなかった
	}
	return total, nil
}
