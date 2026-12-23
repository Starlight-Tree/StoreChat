package warehouse

import (
	"context"
	"fmt"
	"sync/atomic"

	"golang.org/x/sync/errgroup"
)

// forEach は、items を、同時に workers 個までの goroutine で do に渡す。
// 1 つが失敗したら、残りを新しく始めず、最初の失敗を返す（動いているものには、止めるよう ctx で伝える）。
func forEach[T any](ctx context.Context, items []T, workers int, do func(context.Context, T) error) error {
	if workers < 1 {
		return fmt.Errorf("並行の数は 1 以上にしてください（%d）", workers)
	}
	parent := ctx
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(workers)
	for _, item := range items {
		group.Go(func() error {
			if ctx.Err() != nil {
				return nil // 先の失敗か、呼んだ側の取り消しで止まった。この仕事は始めない
			}
			return do(ctx, item)
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	return parent.Err() // 呼んだ側に取り消されて、一部の仕事を流さなかった
}

// mapEach は、items を、同時に workers 個までの goroutine で do に渡し、結果を items の順に返す。
// 1 つが失敗したら、残りを新しく始めず、最初の失敗を返す（forEach と同じ）。
func mapEach[T, R any](ctx context.Context, items []T, workers int, do func(context.Context, T) (R, error)) ([]R, error) {
	results := make([]R, len(items))
	indexes := make([]int, len(items))
	for i := range indexes {
		indexes[i] = i
	}
	err := forEach(ctx, indexes, workers, func(ctx context.Context, i int) error {
		result, err := do(ctx, items[i])
		if err != nil {
			return err
		}
		results[i] = result // 仕事ごとに別の場所に書くので、競合しない
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

// ExportAll は、tasks を、同時に workers 個までの goroutine で流し、載った行数の合計を返す。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を返す（動いている仕事には、止めるよう ctx で伝える）。
func ExportAll(ctx context.Context, source Source, destination Destination, tasks []Task, workers int) (int64, error) {
	var total atomic.Int64
	err := forEach(ctx, tasks, workers, func(ctx context.Context, task Task) error {
		rows, err := Export(ctx, source, destination, task)
		if err != nil {
			return err
		}
		total.Add(rows)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total.Load(), nil
}
