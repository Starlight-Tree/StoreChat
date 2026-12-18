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

// T-264: 突き合わせの違いの数は、キー（先頭の列）ごとに数える。値が違う行・足りない行・余る行が、それぞれ 1 つ。並びは問わない
func TestCountDifferencesCountsChangedMissingAndExtraRowsOnce(t *testing.T) {
	const rows = "2026-09-01,1,2600,14\n2026-09-01,2,1000,5\n2026-09-01,3,0,0\n"
	cases := []struct {
		name           string
		direct, stored string
		want           int64
	}{
		{"同じ", rows, rows, 0},
		{"並びが違うだけ", rows, "2026-09-01,3,0,0\n2026-09-01,1,2600,14\n2026-09-01,2,1000,5\n", 0},
		{"どちらも空", "", "", 0},
		{"値が違う", rows, "2026-09-01,1,2601,14\n2026-09-01,2,1000,5\n2026-09-01,3,0,0\n", 1},
		{"行が足りない", rows, "2026-09-01,1,2600,14\n2026-09-01,3,0,0\n", 1},
		{"行が余る", rows, rows + "2026-09-01,4,5,5\n", 1},
		{"三つとも", rows, "2026-09-01,1,2601,14\n2026-09-01,3,0,0\n2026-09-01,4,5,5\n", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := warehouse.CountDifferences(c.direct, c.stored, 2)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("違いの数: %d（期待は %d）", got, c.want)
			}
		})
	}
}

// T-264: 集計テーブルが空（戻していない）なら、直接集計の行が全部「足りない」
func TestCountDifferencesOfAnEmptyAggregateTableIsEveryDirectRow(t *testing.T) {
	got, err := warehouse.CountDifferences("2026-09-01,1,5\n2026-09-01,2,6\n", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != 2 {
		t.Errorf("違いの数: %d（期待は 2）", got)
	}
}

// T-264: 同じキーの行が 2 つあるなど、CSV の形が崩れているときは、数えずに失敗にする
func TestCountDifferencesRefusesBrokenCSV(t *testing.T) {
	cases := map[string][2]string{
		"同じキーが 2 回": {"2026-09-01,1,5\n2026-09-01,1,5\n", "2026-09-01,1,5\n"},
		"キーの列が足りない": {"2026-09-01\n", "2026-09-01,1,5\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := warehouse.CountDifferences(c[0], c[1], 2); err == nil {
				t.Error("失敗を返しませんでした")
			}
		})
	}
}

// fakeVerifier は、集計と月ごとに、決めた数の違いを返す偽物。複数の goroutine から呼ばれても安全。
type fakeVerifier struct {
	differences map[string]int64 // 「集計 月」ごとの違いの数（無ければ 0）
	failKey     string
	failure     error

	mu    sync.Mutex
	calls int
}

func (f *fakeVerifier) Verify(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month) (int64, error) {
	key := aggregate.Name + " " + month.String()
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if key == f.failKey {
		return 0, f.failure
	}
	return f.differences[key], nil
}

// T-264: 全部の仕事を並行して突き合わせ、違いがあった集計と月だけを、仕事の順に、違う行の数つきで返す
func TestVerifyAllReturnsOnlyTheMonthsWithDifferencesInTaskOrder(t *testing.T) {
	fake := &fakeVerifier{differences: map[string]int64{
		"agg_store_month 2026-07": 1,
		"agg_store_month 2026-03": 2,
	}}

	got, err := warehouse.VerifyAll(context.Background(), fake, aggregateTasksOf(t, 12), 4)
	if err != nil {
		t.Fatal(err)
	}

	var lines []string
	for _, d := range got {
		lines = append(lines, fmt.Sprintf("%s %s: %d", d.Aggregate.Name, d.Month, d.Rows))
	}
	const want = "agg_store_month 2026-03: 2, agg_store_month 2026-07: 1"
	if strings.Join(lines, ", ") != want {
		t.Errorf("違い:\n%s\n期待:\n%s", strings.Join(lines, ", "), want)
	}
	if fake.calls != 12 {
		t.Errorf("突き合わせた仕事の数: %d（期待は 12）", fake.calls)
	}
}

// T-264: 違いがなければ、空を返す
func TestVerifyAllWithoutDifferencesReturnsNothing(t *testing.T) {
	got, err := warehouse.VerifyAll(context.Background(), &fakeVerifier{}, aggregateTasksOf(t, 5), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("違い: %v（期待は 0 件）", got)
	}
}

// T-264: 突き合わせが失敗したら、残りを始めず、集計と月を付けたエラーを返す
func TestVerifyAllStopsAfterAFailureAndNamesIt(t *testing.T) {
	boom := errors.New("DB に届きません")
	fake := &fakeVerifier{failKey: "agg_store_month 2026-03", failure: boom}

	_, err := warehouse.VerifyAll(context.Background(), fake, aggregateTasksOf(t, 10), 1)

	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"agg_store_month", "2026-03"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if fake.calls != 3 {
		t.Errorf("始めた仕事の数: %d（期待は 3）", fake.calls)
	}
}
