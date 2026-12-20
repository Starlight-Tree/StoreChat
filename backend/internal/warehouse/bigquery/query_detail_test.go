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

// copiedSource は、問い合わせに、決めた列と行を返す偽のサーバーにつないだ、写した明細の読み手と、受けた問い合わせ。
func copiedSource(t *testing.T, limit int64, columns []string, rows [][]string) (*bigquery.QueryDetail, func() []askedQuery) {
	t.Helper()
	var mu sync.Mutex
	var asked []askedQuery
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.Path != "/projects/"+project+"/queries" {
			t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var query askedQuery
		if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
			t.Errorf("問い合わせを読めません: %v", err)
		}
		mu.Lock()
		asked = append(asked, query)
		mu.Unlock()
		var fields []map[string]any
		for _, column := range columns {
			name, kind, _ := strings.Cut(column, ":")
			fields = append(fields, map[string]any{"name": name, "type": kind})
		}
		data := []map[string]any{}
		for _, row := range rows {
			var cells []map[string]any
			for _, value := range row {
				cells = append(cells, map[string]any{"v": value})
			}
			data = append(data, map[string]any{"f": cells})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jobComplete":  true,
			"jobReference": map[string]any{"projectId": project, "jobId": "job-1", "location": "asia-northeast1"},
			"totalRows":    strconv.Itoa(len(rows)),
			"schema":       map[string]any{"fields": fields},
			"rows":         data,
		})
	}))
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return bigquery.NewQueryDetail(client, limit), func() []askedQuery {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
}

// T-359: 月ごとの表は、決めた列を決めた順に、その月だけ読む。管理の列は読まない。指定した上限を付ける
func TestQueryDetailReadsOneMonthOfACopiedTable(t *testing.T) {
	source, asked := copiedSource(t, 1<<30,
		[]string{"day_date:DATE", "store_id:INTEGER", "product_id:INTEGER", "units:INTEGER", "price:INTEGER", "sales_amount:INTEGER", "on_promotion:BOOLEAN"},
		[][]string{{"2026-09-01", "1", "101", "10", "200", "2000", "false"}})
	table, month := parsed(t, "sales_daily", "2026-09")

	var csv bytes.Buffer
	rows, err := source.ReadMonth(context.Background(), table, month, &csv)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 1 || csv.String() != "2026-09-01,1,101,10,200,2000,false\n" {
		t.Errorf("%d 行: %q", rows, csv.String())
	}
	query := asked()[0]
	for _, want := range []string{"SELECT day_date, store_id, product_id, units, price, sales_amount, on_promotion FROM storechat_raw_pos.sales_daily", "@start", "@end"} {
		if !strings.Contains(query.Query, want) {
			t.Errorf("SQL に %q がありません:\n%s", want, query.Query)
		}
	}
	if strings.Contains(query.Query, "*") || strings.Contains(query.Query, "datastream_metadata") {
		t.Errorf("管理の列まで読みます:\n%s", query.Query)
	}
	if query.MaximumBytesBilled != "1073741824" || query.UseLegacySQL == nil || *query.UseLegacySQL {
		t.Errorf("課金の上限 %q、useLegacySql %v", query.MaximumBytesBilled, query.UseLegacySQL)
	}
	if got := query.params(); got != "start=DATE:2026-09-01 end=DATE:2026-10-01" {
		t.Errorf("渡した値: %s", got)
	}
}

// T-359: 一覧の表は、月で絞らずに全部読む。月ごとの表を丸ごと、一覧を月で、は読まない
func TestQueryDetailReadsAWholeCopiedList(t *testing.T) {
	source, asked := copiedSource(t, 1<<30, []string{"member_id:INTEGER", "registered_on:DATE"}, [][]string{{"1", "2025-04-30"}})
	list, _ := parsed(t, "members", "")

	var csv bytes.Buffer
	rows, err := source.ReadAll(context.Background(), list, &csv)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 1 || csv.String() != "1,2025-04-30\n" {
		t.Errorf("%d 行: %q", rows, csv.String())
	}
	if query := asked()[0]; query.Query != "SELECT member_id, registered_on FROM storechat_raw_members.members" || len(query.QueryParameters) != 0 {
		t.Errorf("SQL: %q %s", query.Query, query.params())
	}

	monthly, month := parsed(t, "sales_daily", "2026-09")
	if _, err := source.ReadAll(context.Background(), monthly, &csv); err == nil {
		t.Error("月ごとの表を、丸ごと読めました")
	}
	if _, err := source.ReadMonth(context.Background(), list, month, &csv); err == nil {
		t.Error("一覧を、月で読めました")
	}
	if _, err := source.ReadAll(context.Background(), warehouse.Table{Name: "unknown", Whole: true}, &csv); err == nil {
		t.Error("知らない表を読めました")
	}
	if len(asked()) != 1 {
		t.Errorf("断る前に問い合わせました: %d 回", len(asked()))
	}
}

// T-360: 確認と集計の問い合わせの上限は、指定した値にできる
func TestCheckerAndAggregatorTakeAHigherCostLimit(t *testing.T) {
	answer := &fakeAnswer{columns: []string{"row_count"}, values: []string{"1"}}
	list, month := parsed(t, "members", "")
	if _, err := bigquery.NewChecker(answer.client(t), mart).WithLimit(1<<30).Totals(context.Background(), list, month); err != nil {
		t.Fatal(err)
	}
	if got := answer.asked[0].MaximumBytesBilled; got != "1073741824" {
		t.Errorf("確認の上限: %q", got)
	}

	fake := &fakeQueryServer{}
	if err := aggregateSeptember(t, newAggregator(t, fake).WithLimit(1<<30)); err != nil {
		t.Fatal(err)
	}
	if got := fake.query.Configuration.Query.MaximumBytesBilled; got != "1073741824" {
		t.Errorf("集計の上限: %q", got)
	}
}
