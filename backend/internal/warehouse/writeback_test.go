package warehouse_test

import (
	"context"
	"errors"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/warehouse"
)

// fakeMart は、集計の表を読む側（BigQuery）の偽物。複数の goroutine から呼ばれても安全。
type fakeMart struct {
	rowsPerTask int64
	emptyKey    string       // 「集計 月」がこれのとき、0 行を返す
	failKey     string       // 「集計 月」がこれのとき、失敗する
	failure     error        //
	hold        func() error // 読む間に呼ぶ（同時に動く数を確かめるときの待ち）

	mu    sync.Mutex
	reads []string // 読み始めた仕事（「集計 月」）
}

func (f *fakeMart) ReadAggregate(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	key := aggregate.Name + " " + month.String()
	f.mu.Lock()
	f.reads = append(f.reads, key)
	f.mu.Unlock()
	if f.hold != nil {
		if err := f.hold(); err != nil {
			return 0, err
		}
	}
	switch key {
	case f.failKey:
		return 0, f.failure
	case f.emptyKey:
		return 0, nil
	}
	_, _ = io.WriteString(w, key+"\n")
	return f.rowsPerTask, nil
}

func (f *fakeMart) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reads)
}

// fakeAggregateTables は、DB の集計テーブルに書く側の偽物。同時に書いた最大の数を数える。
type fakeAggregateTables struct {
	failKey string // 「集計 月」がこれのとき、失敗する
	failure error

	mu       sync.Mutex
	inFlight int
	max      int
	writes   map[string]string // 書いた仕事ごとの、渡された CSV
	times    map[string]int    // 書いた仕事ごとの回数
}

func (f *fakeAggregateTables) ReplaceAggregate(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month, csv io.Reader) (int64, error) {
	key := aggregate.Name + " " + month.String()
	f.mu.Lock()
	f.inFlight++
	f.max = max(f.max, f.inFlight)
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.inFlight--
		f.mu.Unlock()
	}()
	time.Sleep(2 * time.Millisecond) // 同時に 2 つ書く流し方なら、ここで重なる

	if key == f.failKey {
		return 0, f.failure
	}
	body, err := io.ReadAll(csv)
	if err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writes == nil {
		f.writes, f.times = map[string]string{}, map[string]int{}
	}
	f.writes[key] = string(body)
	f.times[key]++
	return int64(strings.Count(string(body), "\n")) * 7, nil
}

func (f *fakeAggregateTables) writeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.times)
}

// T-262: 戻す流れは、読むのは並行、DB に書くのは 1 本。全部の仕事が 1 回ずつ、読んだ中身のまま書かれ、行数の合計を返す
// （`go test -race` で、データ競合がないことも確かめる）
func TestWriteBackAllReadsInParallelAndWritesOneAtATime(t *testing.T) {
	const limit = 4
	gate := newGate(limit)
	mart := &fakeMart{rowsPerTask: 7, hold: gate.pass}
	tables := &fakeAggregateTables{}
	tasks := aggregateTasksOf(t, 12)

	rows, err := warehouse.WriteBackAll(context.Background(), mart, tables, tasks, limit)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 12*7 {
		t.Errorf("行数の合計: %d（期待は %d）", rows, 12*7)
	}
	if gate.max != limit {
		t.Errorf("同時に読んだ最大の数: %d（期待は上限の %d）", gate.max, limit)
	}
	if tables.max != 1 {
		t.Errorf("同時に書いた最大の数: %d（期待は 1）", tables.max)
	}
	for _, task := range tasks {
		key := task.Aggregate.Name + " " + task.Month.String()
		if tables.times[key] != 1 {
			t.Errorf("%s を書いた回数: %d（期待は 1）", key, tables.times[key])
		}
		if tables.writes[key] != key+"\n" {
			t.Errorf("%s に書いた中身: %q（期待は、同じ仕事で読んだ中身）", key, tables.writes[key])
		}
	}
}

// T-263: 読むのが失敗したら、残りを始めず、集計と月を付けたエラーを返す
func TestWriteBackAllStopsAfterAReadFailureAndNamesIt(t *testing.T) {
	boom := errors.New("BigQuery に届きません")
	mart := &fakeMart{rowsPerTask: 7, failKey: "agg_store_month 2026-03", failure: boom}
	tables := &fakeAggregateTables{}

	// 1 つずつ読むと、3 つ目（2026-03）で失敗する。そのあとの 7 つは、読み始めない
	_, err := warehouse.WriteBackAll(context.Background(), mart, tables, aggregateTasksOf(t, 10), 1)

	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"agg_store_month", "2026-03"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if mart.readCount() != 3 {
		t.Errorf("読み始めた仕事の数: %d（期待は 3）", mart.readCount())
	}
	if tables.times["agg_store_month 2026-03"] != 0 {
		t.Error("読めなかった月を、DB に書きました")
	}
}

// T-263: 書くのが失敗したら、残りを始めず、集計と月を付けたエラーを返す
func TestWriteBackAllStopsAfterAWriteFailureAndNamesIt(t *testing.T) {
	boom := errors.New("DB に届きません")
	mart := &fakeMart{rowsPerTask: 7}
	tables := &fakeAggregateTables{failKey: "agg_store_month 2026-01", failure: boom}

	// 1 つずつ読む。最初の月（2026-01）を書くのが失敗する。次の月を読み始めることはあるが、その先は始めない
	_, err := warehouse.WriteBackAll(context.Background(), mart, tables, aggregateTasksOf(t, 10), 1)

	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"agg_store_month", "2026-01"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if mart.readCount() > 2 {
		t.Errorf("読み始めた仕事の数: %d（期待は 2 以下）", mart.readCount())
	}
	if tables.writeCount() != 0 {
		t.Errorf("失敗のあとに、%d 個の月を書きました", tables.writeCount())
	}
}

// T-263: 0 行の月は、集計がまだ流れていないので、DB を変えずに失敗にする
func TestWriteBackAllFailsOnAMonthWithoutRowsWithoutWritingIt(t *testing.T) {
	mart := &fakeMart{rowsPerTask: 7, emptyKey: "agg_store_month 2026-02"}
	tables := &fakeAggregateTables{}

	_, err := warehouse.WriteBackAll(context.Background(), mart, tables, aggregateTasksOf(t, 3), 1)

	if err == nil {
		t.Fatal("0 行の月があるのに、成功を返しました")
	}
	for _, want := range []string{"agg_store_month", "2026-02", "0 行"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if tables.times["agg_store_month 2026-02"] != 0 {
		t.Error("0 行の月を、DB に書きました")
	}
}

// T-263: 失敗して戻ったあとに、待ったままの goroutine を残さない
func TestWriteBackAllLeavesNoGoroutineWaitingAfterAFailure(t *testing.T) {
	cases := []struct {
		name   string
		mart   *fakeMart
		tables *fakeAggregateTables
	}{
		// 読む側が 4 つ同時に動き、書く側は最初の 1 つで失敗する。読み終えた仕事は、渡す相手がいなくなる
		{"書くのが失敗", &fakeMart{rowsPerTask: 7}, &fakeAggregateTables{failKey: "agg_store_month 2026-01", failure: errors.New("DB に届きません")}},
		{"読むのが失敗", &fakeMart{rowsPerTask: 7, failKey: "agg_store_month 2026-05", failure: errors.New("BigQuery に届きません")}, &fakeAggregateTables{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := runtime.NumGoroutine()

			done := make(chan error, 1)
			go func() {
				_, err := warehouse.WriteBackAll(context.Background(), c.mart, c.tables, aggregateTasksOf(t, 12), 4)
				done <- err
			}()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("失敗を返しませんでした")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("戻りません（待ったままの goroutine があります）")
			}

			// 終わりかけの goroutine が消えるまで、少しだけ待つ
			after := runtime.NumGoroutine()
			for range 100 {
				if after <= before {
					break
				}
				time.Sleep(10 * time.Millisecond)
				after = runtime.NumGoroutine()
			}
			if after > before {
				t.Errorf("goroutine の数: 前 %d、後 %d（残っています）", before, after)
			}
		})
	}
}

// T-263: 並行の数が 1 未満のときは、流さずに断る
func TestWriteBackAllRefusesFewerThanOneWorker(t *testing.T) {
	mart := &fakeMart{rowsPerTask: 7}

	if _, err := warehouse.WriteBackAll(context.Background(), mart, &fakeAggregateTables{}, aggregateTasksOf(t, 3), 0); err == nil {
		t.Fatal("断りませんでした")
	}
	if mart.readCount() != 0 {
		t.Errorf("断ったのに、%d 個の仕事を読みました", mart.readCount())
	}
}
