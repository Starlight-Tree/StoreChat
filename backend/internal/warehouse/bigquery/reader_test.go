package bigquery_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	bq "cloud.google.com/go/bigquery"
	"google.golang.org/api/option"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
)

// fakeTableServer は、BigQuery の代わりの偽のサーバー（ADR-0042）。表の形と、表の行を読む依頼に、決めた答えを返す。
type fakeTableServer struct {
	t    *testing.T
	rows [][]string // 表の行。値は、BigQuery が返す文字の形

	mu    sync.Mutex
	paths []string // 受け取った依頼の先
}

func (f *fakeTableServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	const table = "/projects/" + project + "/datasets/" + mart + "/tables/agg_store_month$202609"
	var answer map[string]any
	switch {
	case r.Method == http.MethodGet && r.URL.Path == table:
		fields := []map[string]any{{"name": "year_month", "type": "DATE", "mode": "REQUIRED"}}
		for _, name := range []string{"store_id", "sales_amount", "units", "customers",
			"month_end_stock", "received", "stockout_item_days", "item_days", "stock_day_sum", "stock_days",
			"visits", "visiting_members", "repeat_members", "member_amount"} {
			fields = append(fields, map[string]any{"name": name, "type": "INTEGER", "mode": "REQUIRED"})
		}
		answer = map[string]any{"schema": map[string]any{"fields": fields}}
	case r.Method == http.MethodGet && r.URL.Path == table+"/data":
		rows := []map[string]any{}
		for _, row := range f.rows {
			cells := []map[string]any{}
			for _, value := range row {
				cells = append(cells, map[string]any{"v": value})
			}
			rows = append(rows, map[string]any{"f": cells})
		}
		answer = map[string]any{"totalRows": strconv.Itoa(len(f.rows)), "rows": rows}
	default:
		f.t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err := json.NewEncoder(w).Encode(answer); err != nil {
		f.t.Errorf("答えを書けません: %v", err)
	}
}

func readSeptember(t *testing.T, fake *fakeTableServer, name string) (string, int64, error) {
	t.Helper()
	fake.t = t
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	var csv bytes.Buffer
	rows, err := bigquery.NewAggregator(client, dataset, mart).ReadAggregate(context.Background(), warehouse.Aggregate{Name: name}, month, &csv)
	return csv.String(), rows, err
}

// T-260: 集計の表の 1 か月分（agg_store_month$202609）を、問い合わせなしで読み、列の順のままの、見出しなしの CSV にする
func TestReadAggregateReadsTheMonthOfTheMartTableInColumnOrder(t *testing.T) {
	fake := &fakeTableServer{rows: [][]string{
		strings.Split("2026-09-01,1,2600,14,9,40,26,1,3,70,2,3,2,1,2400", ","),
		strings.Split("2026-09-01,2,1000,5,3,0,0,0,0,0,0,0,0,0,0", ","),
	}}
	const want = "2026-09-01,1,2600,14,9,40,26,1,3,70,2,3,2,1,2400\n" +
		"2026-09-01,2,1000,5,3,0,0,0,0,0,0,0,0,0,0\n"

	got, rows, err := readSeptember(t, fake, "agg_store_month")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("CSV:\n%s\n期待:\n%s", got, want)
	}
	if rows != 2 {
		t.Errorf("行数: %d（期待は 2）", rows)
	}
	// 読むのは、集計のデータセットの、その月の区切りだけ。問い合わせのジョブ（課金される）は作らない
	for _, path := range fake.paths {
		if !strings.Contains(path, "/datasets/"+mart+"/tables/agg_store_month$202609") {
			t.Errorf("想定していない依頼の先: %s", path)
		}
	}
}

// T-260: 行がない月は、0 行で成功にする（失敗にするのは、戻す流れ）
func TestReadAggregateOfAMonthWithoutRowsIsZeroRowsNotAnError(t *testing.T) {
	got, rows, err := readSeptember(t, &fakeTableServer{}, "agg_store_month")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" || rows != 0 {
		t.Errorf("CSV %q、行数 %d（期待は空と 0）", got, rows)
	}
}

// T-260: 知らない集計は、BigQuery を呼ばずに断る
func TestReadAggregateRefusesAnUnknownAggregateWithoutCallingBigQuery(t *testing.T) {
	fake := &fakeTableServer{}

	_, _, err := readSeptember(t, fake, "agg_unknown")

	if err == nil || !strings.Contains(err.Error(), "agg_unknown") {
		t.Errorf("エラー: %v（期待は、集計の名前を付けた断り）", err)
	}
	if len(fake.paths) != 0 {
		t.Errorf("BigQuery を呼びました: %v", fake.paths)
	}
}
