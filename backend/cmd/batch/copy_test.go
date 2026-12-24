package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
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
	for latest, want := range map[bool]struct{ tables, months int }{false: {21, 2}, true: {14, 1}} {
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

// T-363: 元の DB の接続先は SOURCE_DATABASE_URL、写すストリームは SOURCE_STREAM で受け取る。無ければ、環境変数の名前つきで失敗にする
func TestSourceSettingsComeFromTheEnvironment(t *testing.T) {
	none := func(string) string { return "" }
	url, err := sourceDatabaseURL(func(string) string { return "postgres://source" })
	if err != nil || url != "postgres://source" {
		t.Errorf("接続先: %v", err)
	}
	if _, err := sourceDatabaseURL(none); err == nil || !strings.Contains(err.Error(), "SOURCE_DATABASE_URL") {
		t.Errorf("エラー: %v", err)
	}
	stream, err := sourceStream(func(string) string { return "projects/p/locations/l/streams/s" })
	if err != nil || stream != "projects/p/locations/l/streams/s" {
		t.Errorf("ストリーム: %v", err)
	}
	if _, err := sourceStream(none); err == nil || !strings.Contains(err.Error(), "SOURCE_STREAM") {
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

// End と Confirmed と Restart は、すでに読み終えたスロット（T-364 は、スロットの待ちを見ない）。
func (r *copyRecord) End(context.Context) (warehouse.LSN, error)       { return 1, nil }
func (r *copyRecord) Confirmed(context.Context) (warehouse.LSN, error) { return 1, nil }
func (r *copyRecord) Restart(context.Context) (warehouse.LSN, error)   { return 1, nil }

// T-364: 再開してから決めた時間は動かし、そのあとで比べて、停止する
func TestSyncStageKeepsTheStreamRunningBeforeComparing(t *testing.T) {
	record := &copyRecord{}
	const settle = 30 * time.Millisecond
	copying := &copyConnections{spans: fixedSpans{}, source: record, copied: record, stream: record, slot: record,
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

// slotRecord は、ストリーム・件数・スロットの操作の順を残す偽物。確定位置は、聞かれるたびに 1 つ進む。
type slotRecord struct {
	steps     []string
	end       warehouse.LSN
	confirmed warehouse.LSN
	stuck     bool // 確定位置が進まない
}

func (r *slotRecord) step(name string) {
	if len(r.steps) == 0 || r.steps[len(r.steps)-1] != name {
		r.steps = append(r.steps, name)
	}
}

func (r *slotRecord) Resume(context.Context) error { r.step("resume"); return nil }
func (r *slotRecord) Pause(context.Context) error  { r.step("pause"); return nil }

func (r *slotRecord) Totals(_ context.Context, table warehouse.Table, _ warehouse.Month) (warehouse.Manifest, error) {
	r.step("count")
	sums := map[string]int64{}
	for _, column := range table.Sums() {
		sums[column] = 1
	}
	return warehouse.Manifest{Rows: 1, Sums: sums}, nil
}

func (r *slotRecord) End(context.Context) (warehouse.LSN, error) {
	r.step("end")
	return r.end, nil
}

func (r *slotRecord) Confirmed(context.Context) (warehouse.LSN, error) {
	r.step("slot")
	now := r.confirmed
	if !r.stuck {
		r.confirmed++
	}
	return now, nil
}

// Restart は、起点がすでに末尾にあるスロット（T-461 は、起点の待ちを見ない）。
func (r *slotRecord) Restart(context.Context) (warehouse.LSN, error) { return r.end, nil }

// T-461: 再開した直後の WAL の末尾を覚え、件数と合計がそろったあと、確定位置がそこに届くまで待ってから停止する。
// 届かなければ、停止を掛けてから失敗で終える
func TestSyncStageWaitsForTheSlotToReadThroughTheWAL(t *testing.T) {
	for _, c := range []struct {
		name   string
		stuck  bool
		failed bool
	}{{"届く", false, false}, {"届かない", true, true}} {
		t.Run(c.name, func(t *testing.T) {
			record := &slotRecord{end: 5, stuck: c.stuck}
			copying := &copyConnections{spans: fixedSpans{}, source: record, copied: record, stream: record, slot: record,
				every: time.Millisecond, limit: 20 * time.Millisecond}

			err := syncStage(context.Background(), copying, runOptions{Workers: 1, LatestOnly: true})
			if (err != nil) != c.failed {
				t.Errorf("エラー: %v", err)
			}
			if got := strings.Join(record.steps, " → "); got != "resume → end → count → slot → pause" {
				t.Errorf("順: %s", got)
			}
			if !c.stuck && record.confirmed != 6 {
				t.Errorf("確定位置を %d まで聞きました（5 に届いたら止める）", record.confirmed)
			}
		})
	}
}

// restartRecord は、確定位置は slotRecord と同じに進み、起点は、聞かれるたびに 1 つ進む（restartStuck なら進まない）。
type restartRecord struct {
	slotRecord
	restart        warehouse.LSN
	restartStuck   bool
	restartFailure error // 起点を読めない
}

func (r *restartRecord) Restart(context.Context) (warehouse.LSN, error) {
	r.step("restart")
	if r.restartFailure != nil {
		return 0, r.restartFailure
	}
	now := r.restart
	if !r.restartStuck {
		r.restart++
	}
	return now, nil
}

// T-509: 確定位置が末尾に届いたあと、起点もそこに届くまで待ってから停止する。
// 起点が上限の時間までに届かなくても、警告を残して停止し、成功で終える。起点を読めないときは、停止を掛けてから失敗で終える
func TestSyncStageWaitsForTheRestartPointBeforePausing(t *testing.T) {
	for _, c := range []struct {
		name  string
		stuck bool
	}{{"届く", false}, {"届かない", true}} {
		t.Run(c.name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			record := &restartRecord{slotRecord: slotRecord{end: 5}, restartStuck: c.stuck}
			copying := &copyConnections{spans: fixedSpans{}, source: record, copied: record, stream: record, slot: record,
				every: time.Millisecond, limit: time.Minute, restartLimit: 20 * time.Millisecond}

			if err := syncStage(context.Background(), copying, runOptions{Workers: 1, LatestOnly: true}); err != nil {
				t.Fatalf("エラー: %v", err)
			}
			if got := strings.Join(record.steps, " → "); got != "resume → end → count → slot → restart → pause" {
				t.Errorf("順: %s", got)
			}
			warned := strings.Contains(logs.String(), "level=WARN") && strings.Contains(logs.String(), "待った位置 0/5")
			if warned != c.stuck {
				t.Errorf("警告: %v（記録: %s）", warned, logs.String())
			}
			if !c.stuck && record.restart != 6 {
				t.Errorf("起点を %d まで聞きました（5 に届いたら止める）", record.restart)
			}
		})
	}
}

// T-509: 起点を読めないときは、警告で済ませず、停止を掛けてから失敗で終える（届かないときだけが、警告）
func TestSyncStageFailsWhenTheRestartPointCannotBeRead(t *testing.T) {
	failure := errors.New("スロット storechat_source に起点がありません")
	record := &restartRecord{slotRecord: slotRecord{end: 5}, restartFailure: failure}
	copying := &copyConnections{spans: fixedSpans{}, source: record, copied: record, stream: record, slot: record,
		every: time.Millisecond, limit: time.Minute, restartLimit: time.Minute}

	if err := syncStage(context.Background(), copying, runOptions{Workers: 1, LatestOnly: true}); !errors.Is(err, failure) {
		t.Errorf("エラー: %v", err)
	}
	if got := strings.Join(record.steps, " → "); got != "resume → end → count → slot → restart → pause" {
		t.Errorf("順: %s", got)
	}
}
