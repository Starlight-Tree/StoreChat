package warehouse_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"storechat/internal/warehouse"
)

// fakeFileLoader は、ファイルを載せる側の偽物。渡された仕事と場所を覚え、決めた行数を返す。
type fakeFileLoader struct {
	rows int64
	err  error

	mu     sync.Mutex
	loaded []string // 「表 月 場所」
}

func (f *fakeFileLoader) LoadFile(_ context.Context, table warehouse.Table, month warehouse.Month, location string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loaded = append(f.loaded, table.Name+" "+month.String()+" "+location)
	return f.rows, f.err
}

func loadTask(t *testing.T) []warehouse.Task {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return []warehouse.Task{{Table: table(t, "sales_daily"), Month: month}}
}

// T-318: 置き場の場所を載せる側に渡し、載った行数の合計を返す
func TestLoadAllHandsTheFileLocationToTheLoader(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	landing := &fakeLanding{manifests: map[string]warehouse.Manifest{"sales_daily 2026-09": {Rows: 3}, "stores": {Rows: 3}}}
	loader := &fakeFileLoader{rows: 3}
	tasks := []warehouse.Task{{Table: table(t, "sales_daily"), Month: month}, {Table: table(t, "stores")}}

	rows, err := warehouse.LoadAll(context.Background(), landing, loader, tasks, 1)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 6 {
		t.Errorf("載った行数の合計: %d（期待は 6）", rows)
	}
	want := "sales_daily 2026-09 gs://landing/pos/sales_daily/2026-09.csv|stores 0001-01 gs://landing/pos/stores/all.csv"
	if got := strings.Join(loader.loaded, "|"); got != want {
		t.Errorf("載せた物:\n%s\n期待:\n%s", got, want)
	}
}

// T-318: 行数が送り状と違う・送り状を読めない・載せるのが失敗したときは、表と月を付けたエラーを返す
func TestLoadAllNamesTheTableAndMonthWhenItFails(t *testing.T) {
	boom := errors.New("BigQuery が断りました")
	manifests := map[string]warehouse.Manifest{"sales_daily 2026-09": {Rows: 3}}
	cases := []struct {
		name    string
		landing *fakeLanding
		loader  *fakeFileLoader
		calls   int
		wants   []string
		cause   error
	}{
		{"行数が違う", &fakeLanding{manifests: manifests}, &fakeFileLoader{rows: 2}, 1, []string{"3", "2"}, nil},
		{"送り状を読めない", &fakeLanding{}, &fakeFileLoader{rows: 3}, 0, []string{"送り状"}, nil},
		{"載せるのが失敗", &fakeLanding{manifests: manifests}, &fakeFileLoader{err: boom}, 1, nil, boom},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := warehouse.LoadAll(context.Background(), c.landing, c.loader, loadTask(t), 4)
			if err == nil {
				t.Fatal("成功になりました")
			}
			for _, want := range append([]string{"sales_daily", "2026-09"}, c.wants...) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("エラーに %q がありません: %v", want, err)
				}
			}
			if c.cause != nil && !errors.Is(err, c.cause) {
				t.Errorf("元の理由が残っていません: %v", err)
			}
			if len(c.loader.loaded) != c.calls {
				t.Errorf("載せた回数: %d（期待は %d）", len(c.loader.loaded), c.calls)
			}
		})
	}
}
