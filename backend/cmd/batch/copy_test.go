package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"storechat/internal/warehouse"
)

// fixedSpans は、2026-08 から 2026-09 までデータがある、と答える。empty のときは、データがない。
type fixedSpans struct{ empty bool }

func (f fixedSpans) Span(context.Context, warehouse.Table) (warehouse.Month, warehouse.Month, bool, error) {
	if f.empty {
		return warehouse.Month{}, warehouse.Month{}, false, nil
	}
	first, err := warehouse.ParseMonth("2026-08")
	if err != nil {
		return warehouse.Month{}, warehouse.Month{}, false, err
	}
	last, err := warehouse.ParseMonth("2026-09")
	return first, last, true, err
}

// T-362: 仕事は、元の DB のデータがある期間から作る。売上がなければ失敗にする
func TestCopiedTasksComeFromTheSourceDatabase(t *testing.T) {
	for latest, want := range map[bool]struct{ tables, months int }{false: {15, 2}, true: {10, 1}} {
		tasks, aggregates, err := planCopied(context.Background(), fixedSpans{}, latest)
		if err != nil {
			t.Fatal(err)
		}
		if len(tasks) != want.tables || len(aggregates) != want.months*len(warehouse.Aggregates) {
			t.Errorf("最後の月だけ=%v: 表の仕事 %d、集計の仕事 %d", latest, len(tasks), len(aggregates))
		}
	}
	if _, _, err := planCopied(context.Background(), fixedSpans{empty: true}, false); err == nil || !strings.Contains(err.Error(), "元の DB") {
		t.Errorf("エラー: %v", err)
	}
}

// T-363: SOURCE_STREAM があれば、受け取る・載せるの代わりに、写すを流す
func TestRunCopiesInsteadOfReceivingAndLoading(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"SOURCE_STREAM": "projects/p/locations/l/streams/s"}, "sync → aggregate → deliver → check"},
		{map[string]string{"SOURCE_STREAM": "projects/p/locations/l/streams/s", "POS_API_URL": "https://pos.example"}, "sync → aggregate → deliver → check"},
		{map[string]string{"POS_API_URL": "https://pos.example"}, "receive → load → aggregate → deliver → check"},
		{map[string]string{}, "load → aggregate → deliver → check"},
	}
	for _, c := range cases {
		var order []string
		stage := func(name string) func(context.Context) error {
			return func(context.Context) error {
				order = append(order, name)
				return nil
			}
		}
		run := choosePipeline(func(name string) string { return c.env[name] },
			stage("sync"), stage("receive"), stage("load"), stage("aggregate"), stage("deliver"), stage("check"))
		if err := run.run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(order, " → "); got != c.want {
			t.Errorf("%v: %s（期待は %s）", c.env, got, c.want)
		}
	}
	if !strings.Contains(usageText, "batch sync") {
		t.Error("使い方に batch sync がありません")
	}
}

// T-363: 出どころに合わない命令は断る。元の DB の接続先は SOURCE_DATABASE_URL
func TestCommandsMustFitTheSource(t *testing.T) {
	copying := func(name string) string {
		return map[string]string{"SOURCE_STREAM": "projects/p/locations/l/streams/s"}[name]
	}
	files := func(string) string { return "" }
	for _, command := range []string{"receive", "load", "load-all"} {
		if err := checkCommand(command, copying); err == nil || !strings.Contains(err.Error(), "SOURCE_STREAM") {
			t.Errorf("%s: %v", command, err)
		}
		if err := checkCommand(command, files); err != nil {
			t.Errorf("%s（置き場）: %v", command, err)
		}
	}
	for _, command := range []string{"run", "aggregate", "deliver", "check", "sync"} {
		if err := checkCommand(command, copying); err != nil {
			t.Errorf("%s: %v", command, err)
		}
	}
	if err := checkCommand("sync", files); err == nil || !strings.Contains(err.Error(), "SOURCE_STREAM") {
		t.Errorf("sync: %v", err)
	}
	url, err := sourceDatabaseURL(func(string) string { return "postgres://source" })
	if err != nil || url != "postgres://source" {
		t.Errorf("接続先: %v", err)
	}
	if _, err := sourceDatabaseURL(files); err == nil || !strings.Contains(err.Error(), "SOURCE_DATABASE_URL") {
		t.Errorf("エラー: %v", err)
	}
}

// copyRecord は、ストリームの操作と数えた時刻を記録する偽物（ストリームと、件数を出す側の両方になる）。
type copyRecord struct {
	steps   []string
	resumed time.Time
	counted time.Time
}

func (r *copyRecord) Resume(context.Context) error {
	r.steps, r.resumed = append(r.steps, "resume"), time.Now()
	return nil
}

func (r *copyRecord) Pause(context.Context) error {
	r.steps = append(r.steps, "pause")
	return nil
}

func (r *copyRecord) Totals(_ context.Context, table warehouse.Table, _ warehouse.Month) (warehouse.Manifest, error) {
	if !slices.Contains(r.steps, "count") {
		r.steps, r.counted = append(r.steps, "count"), time.Now()
	}
	sums := map[string]int64{}
	for _, column := range table.Sums() {
		sums[column] = 1
	}
	return warehouse.Manifest{Rows: 1, Sums: sums}, nil
}

// T-364: 再開してから決めた時間は動かし、そのあとで比べて、停止する
func TestSyncStageKeepsTheStreamRunningBeforeComparing(t *testing.T) {
	record := &copyRecord{}
	const settle = 30 * time.Millisecond
	copying := &copyConnections{spans: fixedSpans{}, source: record, copied: record, stream: record,
		settle: settle, every: time.Millisecond, limit: time.Minute}

	if err := syncStage(context.Background(), copying, runOptions{Workers: 1, LatestOnly: true}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(record.steps, " → "); got != "resume → count → pause" {
		t.Errorf("順: %s", got)
	}
	if waited := record.counted.Sub(record.resumed); waited < settle {
		t.Errorf("再開から %s で比べました（少なくとも %s）", waited, settle)
	}
}
