package warehouse_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/warehouse"
)

// laggingTotaler は、decided 回目の問い合わせまで、1 件少ない数を返す（写しが追いつく途中）。
type laggingTotaler struct {
	mu      sync.Mutex
	asked   int
	behind  int
	failure error
}

func (l *laggingTotaler) Totals(context.Context, warehouse.Table, warehouse.Month) (warehouse.Manifest, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked++
	if l.failure != nil {
		return warehouse.Manifest{}, l.failure
	}
	if l.asked <= l.behind {
		return warehouse.Manifest{Rows: 9, Sums: map[string]int64{"customers": 90}}, nil
	}
	return warehouse.Manifest{Rows: 10, Sums: map[string]int64{"customers": 100}}, nil
}

func storeDays(t *testing.T) []warehouse.Task {
	t.Helper()
	table, err := warehouse.ParseTable("store_daily")
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return []warehouse.Task{{Table: table, Month: month}}
}

// T-355: 一致するまで繰り返し、一致したら終わる
func TestWaitForCopyRepeatsUntilTheTotalsMatch(t *testing.T) {
	source, copied := &laggingTotaler{}, &laggingTotaler{behind: 2}
	if err := warehouse.WaitForCopy(context.Background(), source, copied, storeDays(t), time.Millisecond, time.Minute, 1); err != nil {
		t.Fatal(err)
	}
	if copied.asked != 3 {
		t.Errorf("写し先を %d 回数えました（期待は 3 回）", copied.asked)
	}
}

// T-355: 上限の時間を過ぎたら、違う表と月を挙げて失敗にする。数えられないときは、すぐ失敗にする
func TestWaitForCopyGivesUp(t *testing.T) {
	source, copied := &laggingTotaler{}, &laggingTotaler{behind: 1 << 30}
	err := warehouse.WaitForCopy(context.Background(), source, copied, storeDays(t), time.Millisecond, 20*time.Millisecond, 1)
	if err == nil || !strings.Contains(err.Error(), "store_daily 2026-09") || !strings.Contains(err.Error(), "元の DB 10") {
		t.Errorf("エラー: %v", err)
	}

	broken := &laggingTotaler{failure: errors.New("表がありません")}
	err = warehouse.WaitForCopy(context.Background(), source, broken, storeDays(t), time.Millisecond, time.Minute, 1)
	if !errors.Is(err, broken.failure) || broken.asked != 1 {
		t.Errorf("エラー: %v（%d 回）", err, broken.asked)
	}
}

// recordedStream は、呼ばれた順を残す。
type recordedStream struct {
	calls         []string
	resume, pause error
}

func (s *recordedStream) Resume(context.Context) error {
	s.calls = append(s.calls, "resume")
	return s.resume
}

func (s *recordedStream) Pause(ctx context.Context) error {
	s.calls = append(s.calls, "pause")
	if ctx.Err() != nil {
		return ctx.Err() // 取り消された ctx で呼ぶと、停止できない
	}
	return s.pause
}

// T-356: 再開 → 待つ → 停止。再開か待ちが失敗しても（取り消されても）、停止を掛ける
func TestSyncAlwaysPausesAfterResume(t *testing.T) {
	failure := errors.New("失敗")
	for _, c := range []struct {
		name   string
		stream recordedStream
		wait   error
		cancel bool
		calls  []string
		failed bool
	}{
		{"成功", recordedStream{}, nil, false, []string{"resume", "wait", "pause"}, false},
		{"待ちが失敗", recordedStream{}, failure, false, []string{"resume", "wait", "pause"}, true},
		{"待ちの途中で取り消し", recordedStream{}, context.Canceled, true, []string{"resume", "wait", "pause"}, true},
		{"再開が失敗", recordedStream{resume: failure}, nil, false, []string{"resume", "pause"}, true},
		{"停止が失敗", recordedStream{pause: failure}, nil, false, []string{"resume", "wait", "pause"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream := c.stream
			err := warehouse.Sync(ctx, &stream, func(context.Context) error {
				stream.calls = append(stream.calls, "wait")
				if c.cancel {
					cancel()
				}
				return c.wait
			})
			if (err != nil) != c.failed {
				t.Errorf("エラー: %v", err)
			}
			if !slices.Equal(stream.calls, c.calls) {
				t.Errorf("呼んだ順: %v（期待は %v）", stream.calls, c.calls)
			}
		})
	}
}
