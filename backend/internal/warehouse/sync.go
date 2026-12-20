package warehouse

// 元の DB の変更を写すストリームを、夜のバッチの間だけ動かす（docs/adr/0047-source-databases-cdc.md）。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Stream は、変更を写すサービスのストリーム。
type Stream interface {
	// Resume は、ストリームを再開し、動き出すまで待つ。
	Resume(ctx context.Context) error
	// Pause は、ストリームを停止し、止まるまで待つ。止まっていれば、何もしない。
	Pause(ctx context.Context) error
}

// pauseLimit は、後始末の停止に使える時間。
const pauseLimit = 5 * time.Minute

// Sync は、ストリームを再開し、wait で写しが追いつくのを待ってから、停止する。
// 再開か wait が失敗しても、呼んだ側に取り消されても、停止は掛ける（動かしたままにしない）。
func Sync(ctx context.Context, stream Stream, wait func(context.Context) error) error {
	err := stream.Resume(ctx)
	if err != nil {
		err = fmt.Errorf("ストリームを再開できません: %w", err)
	} else {
		err = wait(ctx)
	}
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), pauseLimit)
	defer cancel()
	if pauseErr := stream.Pause(stopping); pauseErr != nil {
		err = errors.Join(err, fmt.Errorf("ストリームを停止できません: %w", pauseErr))
	}
	return err
}

// CheckCopied は、tasks の元の DB（source）と写し先（copied）の件数と合計を比べ、違いがあった表と月だけを、tasks の順に返す。
func CheckCopied(ctx context.Context, source, copied Totaler, tasks []Task, workers int) ([]TableDifference, error) {
	return CheckCopiedInto(ctx, source, copied, "BigQuery", tasks, workers)
}

// CheckCopiedInto は、CheckCopied の、写し先の名前（name）を指定する形。手元の batch local は、写し先がアプリの DB。
func CheckCopiedInto(ctx context.Context, source, copied Totaler, name string, tasks []Task, workers int) ([]TableDifference, error) {
	return checkEach(ctx, tasks, workers, Task.label, func(ctx context.Context, task Task) ([]string, error) {
		from, err := source.Totals(ctx, task.Table, task.Month)
		if err != nil {
			return nil, err
		}
		to, err := copied.Totals(ctx, task.Table, task.Month)
		if err != nil {
			return nil, err
		}
		return compareTotals(task.Table.Sums(), "元の DB", from, name, to), nil
	})
}

// WaitForCopy は、元の DB（source）と写し先（copied）の件数と合計が、tasks の全部で一致するまで、
// every の間を空けて確かめる。limit を過ぎたら、違う表と月を挙げて失敗にする。
func WaitForCopy(ctx context.Context, source, copied Totaler, tasks []Task, every, limit time.Duration, workers int) error {
	deadline := time.Now().Add(limit)
	for {
		differences, err := CheckCopied(ctx, source, copied, tasks, workers)
		if err != nil {
			return err
		}
		if len(differences) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			lines := make([]string, len(differences))
			for i, d := range differences {
				lines[i] = d.Label + ": " + strings.Join(d.Items, "、")
			}
			return fmt.Errorf("%s の間に、写しが追いつきませんでした（%s）", limit, strings.Join(lines, " / "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
	}
}
