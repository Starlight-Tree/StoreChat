package warehouse

import (
	"context"
	"fmt"
	"sync/atomic"

	"golang.org/x/sync/errgroup"
)

// ExportAll は、tasks を、同時に workers 個までの goroutine で流し、載った行数の合計を返す。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を返す（動いている仕事には、止めるよう ctx で伝える）。
func ExportAll(ctx context.Context, source Source, destination Destination, tasks []Task, workers int) (int64, error) {
	if workers < 1 {
		return 0, fmt.Errorf("並行の数は 1 以上にしてください（%d）", workers)
	}
	parent := ctx
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(workers)
	var total atomic.Int64
	for _, task := range tasks {
		group.Go(func() error {
			if ctx.Err() != nil {
				return nil // 先の失敗か、呼んだ側の取り消しで止まった。この仕事は始めない
			}
			rows, err := Export(ctx, source, destination, task)
			if err != nil {
				return err
			}
			total.Add(rows)
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return 0, err
	}
	if err := parent.Err(); err != nil {
		return 0, err // 呼んだ側に取り消されて、一部の仕事を流さなかった
	}
	return total.Load(), nil
}
