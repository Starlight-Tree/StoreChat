package warehouse

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"

	"golang.org/x/sync/errgroup"
)

// parentLists は、ほかの一覧から指される一覧。先に配る。
var parentLists = []string{"regions", "categories", "members"}

// dependentLists は、店舗やカテゴリなど、ほかの一覧を指す一覧のうち、一覧の仲間（店舗・商品）の後に配るもの。読むのは並行なので、並びでなく、段で分ける。
var dependentLists = []string{"delivery_schedules", "lead_times", "event_products"}

// Deliver は、置き場（BigQuery）の一覧・日次の表・集計の表を、アプリの DB に配り、配った行数の合計を返す。
// 順は、一覧（地域 → 店舗、カテゴリ → 商品、会員 → 入庫の予定・入荷までの日数・行事の商品）→ 日次の表 → 集計の表（指す先を、先に入れる）。
// それぞれの中では、読むのは並行、DB に書くのは 1 本。失敗したら、次に進まない。
func Deliver(ctx context.Context, source Source, destination Destination, tasks []Task,
	reader AggregateReader, writer AggregateWriter, aggregates []AggregateTask, workers int) (int64, error) {
	var parents, children, dependents, daily []Task
	for _, task := range tasks {
		switch {
		case !task.Table.Whole:
			daily = append(daily, task)
		case slices.Contains(parentLists, task.Table.Name):
			parents = append(parents, task)
		case slices.Contains(dependentLists, task.Table.Name):
			dependents = append(dependents, task)
		default:
			children = append(children, task)
		}
	}

	read := func(ctx context.Context, task Task) (*bytes.Buffer, int64, error) {
		var csv bytes.Buffer
		var rows int64
		var err error
		if task.Table.Whole {
			rows, err = source.ReadAll(ctx, task.Table, &csv)
		} else {
			rows, err = source.ReadMonth(ctx, task.Table, task.Month, &csv)
		}
		if err != nil {
			return nil, 0, fmt.Errorf("%s を読めません: %w", task.label(), err)
		}
		if rows == 0 {
			return nil, 0, fmt.Errorf("%s が 0 行です（置き場に、まだ載っていません）", task.label())
		}
		return &csv, rows, nil
	}
	write := func(ctx context.Context, task Task, csv io.Reader) (int64, error) {
		var rows int64
		var err error
		if task.Table.Whole {
			rows, err = destination.ReplaceAll(ctx, task.Table, csv)
		} else {
			rows, err = destination.ReplaceMonth(ctx, task.Table, task.Month, csv)
		}
		if err != nil {
			return 0, fmt.Errorf("%s を DB に配れません: %w", task.label(), err)
		}
		return rows, nil
	}

	var total int64
	for _, phase := range [][]Task{parents, children, dependents, daily} {
		rows, err := relay(ctx, phase, workers, read, write, Task.label, "書いた")
		if err != nil {
			return 0, err
		}
		total += rows
	}
	rows, err := WriteBackAll(ctx, reader, writer, aggregates, workers)
	if err != nil {
		return 0, err
	}
	return total + rows, nil
}

// relayed は、読み終えて、DB に書くのを待つ 1 件。
type relayed[T any] struct {
	item T
	csv  *bytes.Buffer
	rows int64
}

// relay は、items を read で読み（同時に workers 個まで）、1 本の goroutine で write に渡し、書いた行数の合計を返す。
// 読む・書くのどちらかが失敗したら、残りを新しく始めず、最初の失敗を返す。読んだ行数と書いた行数が違うときも、失敗にする
// （その失敗の文で、書いた行数を wrote と呼ぶ。「書いた」「戻した」）。
func relay[T any](ctx context.Context, items []T, workers int,
	read func(context.Context, T) (*bytes.Buffer, int64, error),
	write func(context.Context, T, io.Reader) (int64, error),
	label func(T) string, wrote string) (int64, error) {
	if workers < 1 {
		return 0, fmt.Errorf("並行の数は 1 以上にしてください（%d）", workers)
	}
	parent := ctx
	group, ctx := errgroup.WithContext(ctx)
	ready := make(chan relayed[T])

	// 書く側。この 1 本だけが、DB に書く
	var total int64
	group.Go(func() error {
		for result := range ready {
			written, err := write(ctx, result.item, result.csv)
			if err != nil {
				return err
			}
			if written != result.rows {
				return fmt.Errorf("%s の行数が合いません（読んだ %d 行、%s %d 行）", label(result.item), result.rows, wrote, written)
			}
			total += written
		}
		return nil
	})

	// 読む側。読み終えたら、書く側に渡す。書く側が失敗で止まっていたら、渡さずに終わる（待ったままにしない）
	group.Go(func() error {
		defer close(ready)
		return forEach(ctx, items, workers, func(ctx context.Context, item T) error {
			csv, rows, err := read(ctx, item)
			if err != nil {
				return err
			}
			select {
			case ready <- relayed[T]{item: item, csv: csv, rows: rows}:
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
