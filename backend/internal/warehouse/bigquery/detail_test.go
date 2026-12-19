package bigquery_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	bq "cloud.google.com/go/bigquery"
	"google.golang.org/api/option"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
)

// detailSource は、1 つの表の形と行を返す偽のサーバーにつないだ、明細の読み手。
func detailSource(t *testing.T, path string, columns []string, rows [][]string) *bigquery.Detail {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var answer map[string]any
		switch {
		case r.Method == http.MethodGet && r.URL.Path == path:
			var fields []map[string]any
			for _, column := range columns {
				name, kind, _ := strings.Cut(column, ":")
				fields = append(fields, map[string]any{"name": name, "type": kind, "mode": "REQUIRED"})
			}
			answer = map[string]any{"schema": map[string]any{"fields": fields}}
		case r.Method == http.MethodGet && r.URL.Path == path+"/data":
			data := []map[string]any{}
			for _, row := range rows {
				var cells []map[string]any
				for _, value := range row {
					cells = append(cells, map[string]any{"v": value})
				}
				data = append(data, map[string]any{"f": cells})
			}
			answer = map[string]any{"totalRows": strconv.Itoa(len(rows)), "rows": data}
		default:
			t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return bigquery.NewDetail(client)
}

// T-323: 明細の 1 か月分を、システムのデータセットの月の区切りから、列の順のまま読む
func TestDetailReadsAMonthInColumnOrder(t *testing.T) {
	source := detailSource(t, "/projects/"+project+"/datasets/storechat_raw_pos/tables/sales_daily$202609",
		[]string{"day_date:DATE", "store_id:INTEGER", "product_id:INTEGER", "units:INTEGER", "price:INTEGER", "sales_amount:INTEGER", "on_promotion:BOOLEAN"},
		[][]string{{"2026-09-01", "1", "101", "10", "200", "2000", "false"}, {"2026-09-30", "1", "102", "4", "150", "600", "true"}})
	table, month := parsed(t, "sales_daily", "2026-09")

	var csv bytes.Buffer
	rows, err := source.ReadMonth(context.Background(), table, month, &csv)
	if err != nil {
		t.Fatal(err)
	}
	want := "2026-09-01,1,101,10,200,2000,false\n2026-09-30,1,102,4,150,600,true\n"
	if rows != 2 || csv.String() != want {
		t.Errorf("%d 行:\n%s\n期待:\n%s", rows, csv.String(), want)
	}
}

// T-323: 一覧の表は、区切りなしで全部読む。名前にカンマがあっても、1 つの列のまま。月ごとの表は、丸ごとは読まない
func TestDetailReadsAWholeList(t *testing.T) {
	source := detailSource(t, "/projects/"+project+"/datasets/storechat_raw_members/tables/members",
		[]string{"member_id:INTEGER", "registered_on:DATE"}, [][]string{{"1", "2025-04-30"}})
	table, _ := parsed(t, "members", "")

	var csv bytes.Buffer
	rows, err := source.ReadAll(context.Background(), table, &csv)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 1 || csv.String() != "1,2025-04-30\n" {
		t.Errorf("%d 行: %q", rows, csv.String())
	}

	stores := detailSource(t, "/projects/"+project+"/datasets/storechat_raw_pos/tables/stores",
		[]string{"store_id:INTEGER", "store_name:STRING", "region_id:INTEGER", "location_type:STRING"}, [][]string{{"1", "新宿,東口", "1", "station"}})
	list, _ := parsed(t, "stores", "")
	csv.Reset()
	if _, err := stores.ReadAll(context.Background(), list, &csv); err != nil {
		t.Fatal(err)
	}
	if csv.String() != "1,\"新宿,東口\",1,station\n" {
		t.Errorf("CSV: %q", csv.String())
	}

	monthly, _ := parsed(t, "sales_daily", "2026-09")
	if _, err := stores.ReadAll(context.Background(), monthly, &csv); err == nil {
		t.Error("月ごとの表を、丸ごと読めました")
	}
	var _ warehouse.Source = stores
}
