package warehouse_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"storechat/internal/warehouse"
)

// fakeAggregator は、集計を流す側の偽物。複数の goroutine から呼ばれても安全。
type fakeAggregator struct {
	failKey string       // 「集計 月」がこれのとき、失敗する（空なら、失敗しない）
	failure error        //
	hold    func() error // 流す間に呼ぶ（同時に動く数を確かめるときの待ち）

	mu    sync.Mutex
	calls []string // 流した仕事（「集計 月」）。流した順
}

func (f *fakeAggregator) Aggregate(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month) error {
	key := aggregate.Name + " " + month.String()
	f.mu.Lock()
	f.calls = append(f.calls, key)
	f.mu.Unlock()
	if f.hold != nil {
		if err := f.hold(); err != nil {
			return err
		}
	}
	if key == f.failKey {
		return f.failure
	}
	return nil
}

func (f *fakeAggregator) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// aggregateTasksOf は、2026-01 から数えて n か月分の、店舗 × 月の集計の仕事。
func aggregateTasksOf(t *testing.T, n int) []warehouse.AggregateTask {
	t.Helper()
	var tasks []warehouse.AggregateTask
	for _, task := range tasksOf(t, n) {
		tasks = append(tasks, warehouse.AggregateTask{Aggregate: warehouse.Aggregate{Name: "agg_store_month"}, Month: task.Month})
	}
	return tasks
}

func describeAggregates(tasks []warehouse.AggregateTask) string {
	var lines []string
	for _, task := range tasks {
		lines = append(lines, task.Aggregate.Name+" "+task.Month.String())
	}
	return strings.Join(lines, ", ")
}

// T-259: 集計の仕事は、集計ごとに、DB の売上がある最初の月から最後の月まで作る。「最後の月だけ」の指定では最後の月だけ。売上がないときは作らない
func TestPlanAggregatesMakesATaskForEveryMonthWithSales(t *testing.T) {
	aggregates := []warehouse.Aggregate{{Name: "agg_store_month"}, {Name: "agg_product_month"}}
	cases := []struct {
		name       string
		spans      fakeSpans
		latestOnly bool
		want       string
	}{
		{
			name:  "全期間",
			spans: fakeSpans{"sales_daily": {first: "2026-08", last: "2026-10"}},
			want: "agg_store_month 2026-08, agg_store_month 2026-09, agg_store_month 2026-10, " +
				"agg_product_month 2026-08, agg_product_month 2026-09, agg_product_month 2026-10",
		},
		{
			name:       "最後の月だけ",
			spans:      fakeSpans{"sales_daily": {first: "2026-08", last: "2026-10"}},
			latestOnly: true,
			want:       "agg_store_month 2026-10, agg_product_month 2026-10",
		},
		{
			name:  "売上がない",
			spans: fakeSpans{"inventory_daily": {first: "2026-08", last: "2026-10"}},
			want:  "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tasks, err := warehouse.PlanAggregates(context.Background(), c.spans, aggregates, c.latestOnly)
			if err != nil {
				t.Fatal(err)
			}
			if got := describeAggregates(tasks); got != c.want {
				t.Errorf("仕事:\n%s\n期待:\n%s", got, c.want)
			}
		})
	}
}

// T-259: 期間を調べられないときは、仕事を作らずに失敗する
func TestPlanAggregatesFailsWhenTheSpanCannotBeRead(t *testing.T) {
	boom := errors.New("DB に届きません")

	_, err := warehouse.PlanAggregates(context.Background(), failingSpans{boom}, []warehouse.Aggregate{{Name: "agg_store_month"}}, false)

	if !errors.Is(err, boom) {
		t.Errorf("元の理由が残っていません: %v", err)
	}
}

type failingSpans struct{ err error }

func (s failingSpans) Span(context.Context, warehouse.Table) (warehouse.Month, warehouse.Month, bool, error) {
	return warehouse.Month{}, warehouse.Month{}, false, s.err
}

// T-259: 並行して流す集計は、全部の仕事が 1 回ずつ流れる
func TestAggregateAllRunsEveryTaskOnce(t *testing.T) {
	fake := &fakeAggregator{}
	tasks := aggregateTasksOf(t, 12)

	if err := warehouse.AggregateAll(context.Background(), fake, tasks, 4); err != nil {
		t.Fatal(err)
	}

	seen := map[string]int{}
	for _, call := range fake.calls {
		seen[call]++
	}
	if len(seen) != 12 {
		t.Errorf("流した仕事の数: %d（期待は 12）", len(seen))
	}
	for call, times := range seen {
		if times != 1 {
			t.Errorf("%s を流した回数: %d（期待は 1）", call, times)
		}
	}
}

// T-259: 同時に動く仕事の数は、決めた上限まで増え、超えない（`go test -race` で、データ競合がないことも確かめる）
func TestAggregateAllRunsAsManyTasksAtOnceAsTheLimit(t *testing.T) {
	for _, limit := range []int{1, 4} {
		t.Run(fmt.Sprintf("上限 %d", limit), func(t *testing.T) {
			gate := newGate(limit)
			fake := &fakeAggregator{hold: gate.pass}

			if err := warehouse.AggregateAll(context.Background(), fake, aggregateTasksOf(t, limit*3), limit); err != nil {
				t.Fatal(err)
			}
			if gate.max != limit {
				t.Errorf("同時に動いた最大の数: %d（期待は上限の %d）", gate.max, limit)
			}
		})
	}
}

// T-259: 1 つが失敗したら、残りの仕事を新しく始めず、その失敗（集計と月つき）を返す
func TestAggregateAllStopsStartingTasksAfterTheFirstFailureAndNamesIt(t *testing.T) {
	boom := errors.New("課金の上限を超えました")
	fake := &fakeAggregator{failKey: "agg_store_month 2026-03", failure: boom}

	// 1 つずつ流すと、3 つ目（2026-03）で失敗する。そのあとの 7 つは、始めない
	err := warehouse.AggregateAll(context.Background(), fake, aggregateTasksOf(t, 10), 1)

	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"agg_store_month", "2026-03"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if fake.callCount() != 3 {
		t.Errorf("流し始めた仕事の数: %d（期待は 3）", fake.callCount())
	}
}
