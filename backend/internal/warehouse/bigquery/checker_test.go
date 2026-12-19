package bigquery_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	bq "cloud.google.com/go/bigquery"
	"google.golang.org/api/option"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
)

// askedQuery は、偽のサーバーが受け取った問い合わせ。
type askedQuery struct {
	Query              string `json:"query"`
	MaximumBytesBilled string `json:"maximumBytesBilled"`
	UseLegacySQL       *bool  `json:"useLegacySql"`
	QueryParameters    []struct {
		Name          string `json:"name"`
		ParameterType struct {
			Type string `json:"type"`
		} `json:"parameterType"`
		ParameterValue struct {
			Value string `json:"value"`
		} `json:"parameterValue"`
	} `json:"queryParameters"`
}

func (q askedQuery) params() string {
	var params []string
	for _, p := range q.QueryParameters {
		params = append(params, p.Name+"="+p.ParameterType.Type+":"+p.ParameterValue.Value)
	}
	return strings.Join(params, " ")
}

// fakeAnswer は、問い合わせに、決めた 1 行を返す BigQuery の偽のサーバー。
type fakeAnswer struct {
	columns []string // 列の名前（どれも整数）
	values  []string
	failure string // 問い合わせを断るときの理由

	mu    sync.Mutex
	asked []askedQuery
}

func (f *fakeAnswer) client(t *testing.T) *bq.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.Path != "/projects/"+project+"/queries" {
			t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var asked askedQuery
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			t.Errorf("問い合わせを読めません: %v", err)
		}
		f.mu.Lock()
		f.asked = append(f.asked, asked)
		f.mu.Unlock()
		if f.failure != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":400,"message":"`+f.failure+`","errors":[{"reason":"invalidQuery","message":"`+f.failure+`"}]}}`)
			return
		}
		var fields, cells []map[string]string
		for i, column := range f.columns {
			fields = append(fields, map[string]string{"name": column, "type": "INTEGER"})
			cells = append(cells, map[string]string{"v": f.values[i]})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jobComplete":  true,
			"jobReference": map[string]any{"projectId": project, "jobId": "job-1", "location": "asia-northeast1"},
			"totalRows":    "1",
			"schema":       map[string]any{"fields": fields},
			"rows":         []map[string]any{{"f": cells}},
		})
	}))
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func parsed(t *testing.T, name, month string) (warehouse.Table, warehouse.Month) {
	t.Helper()
	table, err := warehouse.ParseTable(name)
	if err != nil {
		t.Fatal(err)
	}
	if table.Whole {
		return table, warehouse.Month{}
	}
	parsed, err := warehouse.ParseMonth(month)
	if err != nil {
		t.Fatal(err)
	}
	return table, parsed
}

// T-319: 明細の件数と合計を、その月だけ、課金の上限を付けて出す
func TestTotalsCountsAndSumsTheMonthWithACostLimit(t *testing.T) {
	fake := &fakeAnswer{columns: []string{"row_count", "units", "sales_amount"}, values: []string{"2", "14", "2600"}}
	table, month := parsed(t, "sales_daily", "2026-09")

	totals, err := bigquery.NewChecker(fake.client(t), mart).Totals(context.Background(), table, month)
	if err != nil {
		t.Fatal(err)
	}
	if totals.Rows != 2 || totals.Sums["units"] != 14 || totals.Sums["sales_amount"] != 2600 || len(totals.Sums) != 2 {
		t.Errorf("件数と合計: %+v", totals)
	}
	if len(fake.asked) != 1 {
		t.Fatalf("問い合わせの数: %d", len(fake.asked))
	}
	asked := fake.asked[0]
	for _, want := range []string{"storechat_raw_pos.sales_daily", "COUNT(*)", "SUM(units)", "SUM(sales_amount)", "@start", "@end"} {
		if !strings.Contains(asked.Query, want) {
			t.Errorf("SQL に %q がありません:\n%s", want, asked.Query)
		}
	}
	if asked.MaximumBytesBilled != "104857600" || asked.UseLegacySQL == nil || *asked.UseLegacySQL {
		t.Errorf("課金の上限 %q、useLegacySql %v", asked.MaximumBytesBilled, asked.UseLegacySQL)
	}
	if got := asked.params(); got != "start=DATE:2026-09-01 end=DATE:2026-10-01" {
		t.Errorf("渡した値: %s", got)
	}
}

// T-319: 一覧の表は、月で絞らず、件数だけを出す。問い合わせが失敗したら、BigQuery の理由を付けて返す
func TestTotalsCountsAListAndReturnsTheReason(t *testing.T) {
	fake := &fakeAnswer{columns: []string{"row_count"}, values: []string{"20000"}}
	table, month := parsed(t, "members", "")

	totals, err := bigquery.NewChecker(fake.client(t), mart).Totals(context.Background(), table, month)
	if err != nil {
		t.Fatal(err)
	}
	if totals.Rows != 20000 || len(totals.Sums) != 0 {
		t.Errorf("件数と合計: %+v", totals)
	}
	if asked := fake.asked[0]; !strings.Contains(asked.Query, "storechat_raw_members.members") || strings.Contains(asked.Query, "@start") {
		t.Errorf("SQL:\n%s", asked.Query)
	}

	failing := &fakeAnswer{failure: "Exceeded limit on bytes billed"}
	if _, err := bigquery.NewChecker(failing.client(t), mart).Totals(context.Background(), table, month); err == nil || !strings.Contains(err.Error(), "Exceeded limit") {
		t.Errorf("エラー: %v", err)
	}
}
