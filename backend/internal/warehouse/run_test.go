package warehouse_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/warehouse"
)

// fakeWarehouse は、読む側と載せる側を兼ねる偽物。複数の goroutine から呼ばれても安全。
type fakeWarehouse struct {
	rowsPerTask int64
	failMonth   string // この月を読むと失敗する（空なら、失敗しない）
	failure     error
	hold        func() error // 読む間に呼ぶ（同時に動く数を確かめるときの待ち）

	mu    sync.Mutex
	reads []string       // 読んだ仕事（「表 月」）。読んだ順
	loads map[string]int // 載せた仕事ごとの回数
}

func (f *fakeWarehouse) ReadMonth(_ context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	f.mu.Lock()
	f.reads = append(f.reads, table.Name+" "+month.String())
	f.mu.Unlock()
	if f.hold != nil {
		if err := f.hold(); err != nil {
			return 0, err
		}
	}
	if month.String() == f.failMonth {
		return 0, f.failure
	}
	_, _ = io.WriteString(w, "row\n")
	return f.rowsPerTask, nil
}

func (f *fakeWarehouse) ReplaceMonth(_ context.Context, table warehouse.Table, month warehouse.Month, _ io.Reader) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loads == nil {
		f.loads = map[string]int{}
	}
	f.loads[table.Name+" "+month.String()]++
	return f.rowsPerTask, nil
}

func (f *fakeWarehouse) ReadAll(_ context.Context, table warehouse.Table, w io.Writer) (int64, error) {
	f.mu.Lock()
	f.reads = append(f.reads, table.Name)
	f.mu.Unlock()
	_, _ = io.WriteString(w, "row\n")
	return f.rowsPerTask, nil
}

func (f *fakeWarehouse) ReplaceAll(_ context.Context, table warehouse.Table, _ io.Reader) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loads == nil {
		f.loads = map[string]int{}
	}
	f.loads[table.Name]++
	return f.rowsPerTask, nil
}

func (f *fakeWarehouse) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reads)
}

// gate は、同時に動いた仕事の最大の数を数える。上限の数の仕事が揃うまで、どの仕事も先へ進めない。
// 上限より少ない数でしか動かない流し方は、揃わずに失敗になる。上限を超えて動く流し方は、max に出る。
type gate struct {
	limit  int
	opened chan struct{}
	once   sync.Once

	mu       sync.Mutex
	inFlight int
	max      int
}

func newGate(limit int) *gate { return &gate{limit: limit, opened: make(chan struct{})} }

func (g *gate) pass() error {
	g.mu.Lock()
	g.inFlight++
	g.max = max(g.max, g.inFlight)
	if g.inFlight >= g.limit {
		g.once.Do(func() { close(g.opened) })
	}
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.inFlight--
		g.mu.Unlock()
	}()

	select {
	case <-g.opened:
	case <-time.After(5 * time.Second):
		return fmt.Errorf("同時に動く仕事が %d 個になりません", g.limit)
	}
	time.Sleep(10 * time.Millisecond) // 上限を超えて始まる仕事があれば、ここで重なる
	return nil
}

// tasksOf は、2026-01 から数えて n か月分の、sales_daily の仕事。
func tasksOf(t *testing.T, n int) []warehouse.Task {
	t.Helper()
	first, err := warehouse.ParseMonth("2026-01")
	if err != nil {
		t.Fatal(err)
	}
	last, err := warehouse.ParseMonth(fmt.Sprintf("2026-%02d", n))
	if err != nil {
		t.Fatal(err)
	}
	var tasks []warehouse.Task
	for _, month := range warehouse.Months(first, last) {
		tasks = append(tasks, warehouse.Task{Table: warehouse.Table{Name: "sales_daily"}, Month: month})
	}
	return tasks
}

// T-243: 並行して流す仕事は、全部が 1 回ずつ流れ、載った行数の合計を返す
func TestExportAllRunsEveryTaskOnceAndSumsTheRows(t *testing.T) {
	fake := &fakeWarehouse{rowsPerTask: 7}
	tasks := tasksOf(t, 12)

	rows, err := warehouse.ExportAll(context.Background(), fake, fake, tasks, 4)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 12*7 {
		t.Errorf("行数の合計: %d（期待は %d）", rows, 12*7)
	}
	if len(fake.loads) != 12 {
		t.Errorf("載せた仕事の数: %d（期待は 12）", len(fake.loads))
	}
	for _, task := range tasks {
		key := task.Table.Name + " " + task.Month.String()
		if fake.loads[key] != 1 {
			t.Errorf("%s を載せた回数: %d（期待は 1）", key, fake.loads[key])
		}
	}
	if fake.readCount() != 12 {
		t.Errorf("読んだ回数: %d（期待は 12）", fake.readCount())
	}
}

// T-244: 同時に動く仕事の数は、決めた上限を超えない
func TestExportAllNeverRunsMoreTasksAtOnceThanTheLimit(t *testing.T) {
	for _, limit := range []int{1, 4} {
		t.Run(fmt.Sprintf("上限 %d", limit), func(t *testing.T) {
			gate := newGate(limit)
			fake := &fakeWarehouse{rowsPerTask: 1, hold: gate.pass}

			if _, err := warehouse.ExportAll(context.Background(), fake, fake, tasksOf(t, limit*3), limit); err != nil {
				t.Fatal(err)
			}
			if gate.max != limit {
				t.Errorf("同時に動いた最大の数: %d（期待は上限の %d）", gate.max, limit)
			}
		})
	}
}

// T-245: 1 つが失敗したら、残りの仕事を新しく始めず、その失敗（表と月つき）を返す
func TestExportAllStopsStartingTasksAfterTheFirstFailure(t *testing.T) {
	boom := errors.New("DB に届きません")
	fake := &fakeWarehouse{rowsPerTask: 1, failMonth: "2026-03", failure: boom}

	// 1 つずつ流すと、3 つ目（2026-03）で失敗する。そのあとの 7 つは、始めない
	_, err := warehouse.ExportAll(context.Background(), fake, fake, tasksOf(t, 10), 1)
	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"sales_daily", "2026-03"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if fake.readCount() != 3 {
		t.Errorf("読み始めた仕事の数: %d（期待は 3）", fake.readCount())
	}
}

// T-246: 並行の数が 1 未満のときは、流さずに断る
func TestExportAllRefusesFewerThanOneWorker(t *testing.T) {
	for _, workers := range []int{0, -1} {
		t.Run(fmt.Sprintf("並行の数 %d", workers), func(t *testing.T) {
			fake := &fakeWarehouse{rowsPerTask: 1}

			if _, err := warehouse.ExportAll(context.Background(), fake, fake, tasksOf(t, 3), workers); err == nil {
				t.Fatal("断りませんでした")
			}
			if fake.readCount() != 0 {
				t.Errorf("断ったのに、%d 個の仕事を流しました", fake.readCount())
			}
		})
	}
}
