package bigquery_test

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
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

const (
	project = "test-project"
	dataset = "storechat_raw"

	september = "2026-09-01,1,101,10,200,2000,false\n2026-09-30,1,102,4,150,600,false\n"
)

// received は、偽のサーバーが受け取った依頼。
type received struct {
	createCalls int
	table       tableRequest
	load        loadRequest
	csv         string
}

type tableRequest struct {
	TableReference struct {
		DatasetID string `json:"datasetId"`
		TableID   string `json:"tableId"`
	} `json:"tableReference"`
	TimePartitioning struct {
		Type  string `json:"type"`
		Field string `json:"field"`
	} `json:"timePartitioning"`
	Schema struct {
		Fields []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"fields"`
	} `json:"schema"`
}

type loadRequest struct {
	Configuration struct {
		Load struct {
			DestinationTable struct {
				DatasetID string `json:"datasetId"`
				TableID   string `json:"tableId"`
			} `json:"destinationTable"`
			WriteDisposition string `json:"writeDisposition"`
		} `json:"load"`
	} `json:"configuration"`
}

// fakeBigQuery は、BigQuery の代わりの偽のサーバー（ADR-0042）。依頼を覚え、決めた答えを返す。
type fakeBigQuery struct {
	t           *testing.T
	tableExists bool           // 表を作る依頼に「もうある」と答える
	outputRows  int64          // 読み込みジョブが、載せたと答える行数
	jobFailure  map[string]any // 読み込みジョブが、失敗で終わるときの理由

	mu   sync.Mutex
	seen received
}

func (f *fakeBigQuery) received() received {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seen
}

func (f *fakeBigQuery) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/projects/"+project+"/datasets/"+dataset+"/tables":
		f.seen.createCalls++
		if err := json.NewDecoder(r.Body).Decode(&f.seen.table); err != nil {
			f.t.Errorf("表を作る依頼を読めません: %v", err)
		}
		if f.tableExists {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":{"code":409,"message":"Already Exists: Table `+project+`:`+dataset+`.sales_daily","errors":[{"reason":"duplicate","message":"Already Exists"}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{}`)
	case r.Method == http.MethodPost && r.URL.Path == "/upload/bigquery/v2/projects/"+project+"/jobs":
		f.readLoad(r)
		f.writeJob(w)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/projects/"+project+"/jobs/"):
		f.writeJob(w)
	default:
		f.t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

// readLoad は、読み込みの依頼（設定の JSON と、CSV の 2 つの部分）を覚える。
func (f *fakeBigQuery) readLoad(r *http.Request) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		f.t.Errorf("読み込みの依頼の形: %v", err)
		return
	}
	parts := multipart.NewReader(r.Body, params["boundary"])
	config, err := parts.NextPart()
	if err != nil {
		f.t.Errorf("設定の部分: %v", err)
		return
	}
	if err := json.NewDecoder(config).Decode(&f.seen.load); err != nil {
		f.t.Errorf("設定の JSON: %v", err)
	}
	data, err := parts.NextPart()
	if err != nil {
		f.t.Errorf("CSV の部分: %v", err)
		return
	}
	body, err := io.ReadAll(data)
	if err != nil {
		f.t.Errorf("CSV を読めません: %v", err)
	}
	f.seen.csv = string(body)
}

func (f *fakeBigQuery) writeJob(w http.ResponseWriter) {
	status := map[string]any{"state": "DONE"}
	if f.jobFailure != nil {
		status["errorResult"] = f.jobFailure
		status["errors"] = []any{f.jobFailure}
	}
	err := json.NewEncoder(w).Encode(map[string]any{
		"jobReference": map[string]any{"projectId": project, "jobId": "job-1", "location": "asia-northeast1"},
		"status":       status,
		"statistics":   map[string]any{"load": map[string]any{"outputRows": strconv.FormatInt(f.outputRows, 10)}},
	})
	if err != nil {
		f.t.Errorf("答えを書けません: %v", err)
	}
}

func newDestination(t *testing.T, fake *fakeBigQuery) *bigquery.Destination {
	t.Helper()
	fake.t = t
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return bigquery.NewDestination(client, dataset)
}

func replaceSeptember(t *testing.T, destination *bigquery.Destination) (int64, error) {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return destination.ReplaceMonth(context.Background(), warehouse.Table{Name: "sales_daily"}, month, strings.NewReader(september))
}

// T-238: 表が無いときは、月の区切りつきで作り、その月の区切り（sales_daily$202609）を CSV で上書きして、載った行数を返す
func TestReplaceMonthCreatesTheMonthlyTableAndOverwritesTheMonth(t *testing.T) {
	fake := &fakeBigQuery{outputRows: 2}

	rows, err := replaceSeptember(t, newDestination(t, fake))
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Errorf("載った行数: %d（期待は 2）", rows)
	}

	got := fake.received()
	table := got.table
	if table.TableReference.DatasetID != dataset || table.TableReference.TableID != "sales_daily" {
		t.Errorf("作った表: %+v", table.TableReference)
	}
	if table.TimePartitioning.Type != "MONTH" || table.TimePartitioning.Field != "day_date" {
		t.Errorf("表の区切り: %+v（期待は day_date の月ごと）", table.TimePartitioning)
	}
	// 列は、DB から読む CSV（postgres の Source）と、同じ順・同じ型にする
	var columns []string
	for _, field := range table.Schema.Fields {
		columns = append(columns, field.Name+":"+field.Type)
	}
	const wantColumns = "day_date:DATE store_id:INTEGER product_id:INTEGER units:INTEGER price:INTEGER sales_amount:INTEGER on_promotion:BOOLEAN"
	if strings.Join(columns, " ") != wantColumns {
		t.Errorf("表の列:\n%s\n期待:\n%s", strings.Join(columns, " "), wantColumns)
	}

	load := got.load.Configuration.Load
	if load.DestinationTable.DatasetID != dataset || load.DestinationTable.TableID != "sales_daily$202609" {
		t.Errorf("載せた先: %+v（期待は %s の sales_daily$202609）", load.DestinationTable, dataset)
	}
	if load.WriteDisposition != "WRITE_TRUNCATE" {
		t.Errorf("載せ方: %q（期待は WRITE_TRUNCATE。同じ月を流し直すと、同じ結果になる）", load.WriteDisposition)
	}
	if got.csv != september {
		t.Errorf("載せた CSV:\n%s\n期待:\n%s", got.csv, september)
	}
}

// T-238: 表がもうあるときも、失敗にせず、同じように、その月の区切りを上書きする
func TestReplaceMonthOverwritesTheMonthOfAnExistingTable(t *testing.T) {
	fake := &fakeBigQuery{outputRows: 2, tableExists: true}

	rows, err := replaceSeptember(t, newDestination(t, fake))
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Errorf("載った行数: %d（期待は 2）", rows)
	}
	got := fake.received()
	if got.load.Configuration.Load.DestinationTable.TableID != "sales_daily$202609" || got.csv != september {
		t.Errorf("載せた先 %+v、CSV %q", got.load.Configuration.Load.DestinationTable, got.csv)
	}
}

// T-239: 読み込みが失敗で終わったら、BigQuery の理由（reason と message）を付けたエラーを返す
func TestReplaceMonthReturnsTheReasonBigQueryGaveWhenTheLoadFails(t *testing.T) {
	const reason, message = "invalid", "CSV table references column position 7, but line contains only 6 columns."
	fake := &fakeBigQuery{jobFailure: map[string]any{"reason": reason, "message": message}}

	rows, err := replaceSeptember(t, newDestination(t, fake))
	if err == nil {
		t.Fatal("読み込みが失敗したのに、成功になりました")
	}
	for _, want := range []string{reason, message} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if rows != 0 {
		t.Errorf("失敗なのに、載った行数が %d です", rows)
	}
}

// T-250: 在庫・客数・時間帯別の売上・会員の来店も、表ごとの列で、月の区切り（表$202609）を CSV で上書きする
func TestReplaceMonthOverwritesTheMonthOfTheOtherMonthlyTables(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	// 列は、postgres の Source が書く CSV と、同じ順・同じ型にする
	tables := []struct {
		name    string
		columns string
		csv     string
	}{
		{"inventory_daily", "day_date:DATE store_id:INTEGER product_id:INTEGER stock_end:INTEGER received:INTEGER stocked_out:BOOLEAN",
			"2026-09-01,1,101,40,20,false\n2026-09-30,1,102,0,6,true\n"},
		{"store_daily", "day_date:DATE store_id:INTEGER customers:INTEGER",
			"2026-09-01,1,7\n2026-09-30,1,2\n"},
		{"hourly_sales", "day_date:DATE store_id:INTEGER hour:INTEGER sales_amount:INTEGER",
			"2026-09-01,1,8,1500\n2026-09-30,1,12,600\n"},
		{"member_visits", "visit_id:INTEGER member_id:INTEGER day_date:DATE store_id:INTEGER amount:INTEGER",
			"4,1,2026-09-01,1,800\n2,2,2026-09-30,1,600\n"},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			fake := &fakeBigQuery{outputRows: 2}
			rows, err := newDestination(t, fake).ReplaceMonth(context.Background(), warehouse.Table{Name: table.name}, month, strings.NewReader(table.csv))
			if err != nil {
				t.Fatal(err)
			}
			if rows != 2 {
				t.Errorf("載った行数: %d（期待は 2）", rows)
			}

			got := fake.received()
			created := got.table
			if created.TableReference.DatasetID != dataset || created.TableReference.TableID != table.name {
				t.Errorf("作った表: %+v", created.TableReference)
			}
			if created.TimePartitioning.Type != "MONTH" || created.TimePartitioning.Field != "day_date" {
				t.Errorf("表の区切り: %+v（期待は day_date の月ごと）", created.TimePartitioning)
			}
			var columns []string
			for _, field := range created.Schema.Fields {
				columns = append(columns, field.Name+":"+field.Type)
			}
			if strings.Join(columns, " ") != table.columns {
				t.Errorf("表の列:\n%s\n期待:\n%s", strings.Join(columns, " "), table.columns)
			}

			load := got.load.Configuration.Load
			if load.DestinationTable.DatasetID != dataset || load.DestinationTable.TableID != table.name+"$202609" {
				t.Errorf("載せた先: %+v（期待は %s の %s$202609）", load.DestinationTable, dataset, table.name)
			}
			if load.WriteDisposition != "WRITE_TRUNCATE" {
				t.Errorf("載せ方: %q（期待は WRITE_TRUNCATE）", load.WriteDisposition)
			}
			if got.csv != table.csv {
				t.Errorf("載せた CSV:\n%s\n期待:\n%s", got.csv, table.csv)
			}
		})
	}
}

// masterTables は、一覧の表（月で区切らない表）の、BigQuery での列と、例の CSV。列は、postgres の Source が書く CSV と同じ順・同じ型にする。
var masterTables = []struct {
	name    string
	columns string
	csv     string
}{
	{"stores", "store_id:INTEGER store_name:STRING region_id:INTEGER location_type:STRING",
		"1,新宿店,1,station\n2,渋谷店,1,station\n"},
	{"products", "product_id:INTEGER product_name:STRING category_id:INTEGER base_price:INTEGER",
		"101,牛乳 1L,1,200\n102,緑茶 500ml,1,150\n"},
	{"categories", "category_id:INTEGER category_name:STRING",
		"1,飲料\n2,\"パン,\"\"焼き立て\"\"\"\n"},
}

// T-252: 一覧の表は、月の区切りを付けず、表を丸ごと CSV で上書きする。表が無ければ、区切りなしで作る
func TestReplaceAllCreatesTheTableWithoutPartitionsAndOverwritesIt(t *testing.T) {
	for _, table := range masterTables {
		t.Run(table.name, func(t *testing.T) {
			fake := &fakeBigQuery{outputRows: 2}
			rows, err := newDestination(t, fake).ReplaceAll(context.Background(), warehouse.Table{Name: table.name}, strings.NewReader(table.csv))
			if err != nil {
				t.Fatal(err)
			}
			if rows != 2 {
				t.Errorf("載った行数: %d（期待は 2）", rows)
			}

			got := fake.received()
			created := got.table
			if created.TableReference.DatasetID != dataset || created.TableReference.TableID != table.name {
				t.Errorf("作った表: %+v", created.TableReference)
			}
			if created.TimePartitioning.Type != "" || created.TimePartitioning.Field != "" {
				t.Errorf("表の区切り: %+v（一覧の表は、月で区切らない）", created.TimePartitioning)
			}
			var columns []string
			for _, field := range created.Schema.Fields {
				columns = append(columns, field.Name+":"+field.Type)
			}
			if strings.Join(columns, " ") != table.columns {
				t.Errorf("表の列:\n%s\n期待:\n%s", strings.Join(columns, " "), table.columns)
			}

			load := got.load.Configuration.Load
			if load.DestinationTable.DatasetID != dataset || load.DestinationTable.TableID != table.name {
				t.Errorf("載せた先: %+v（期待は %s の %s。月の区切り $ は付けない）", load.DestinationTable, dataset, table.name)
			}
			if load.WriteDisposition != "WRITE_TRUNCATE" {
				t.Errorf("載せ方: %q（期待は WRITE_TRUNCATE。流し直すと、同じ結果になる）", load.WriteDisposition)
			}
			if got.csv != table.csv {
				t.Errorf("載せた CSV:\n%s\n期待:\n%s", got.csv, table.csv)
			}
		})
	}
}

// T-252: 表がもうあるときも、失敗にせず、同じように、表を丸ごと上書きする
func TestReplaceAllOverwritesAnExistingTable(t *testing.T) {
	table := masterTables[0]
	fake := &fakeBigQuery{outputRows: 2, tableExists: true}

	rows, err := newDestination(t, fake).ReplaceAll(context.Background(), warehouse.Table{Name: table.name}, strings.NewReader(table.csv))
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Errorf("載った行数: %d（期待は 2）", rows)
	}
	got := fake.received()
	if got.load.Configuration.Load.DestinationTable.TableID != table.name || got.csv != table.csv {
		t.Errorf("載せた先 %+v、CSV %q", got.load.Configuration.Load.DestinationTable, got.csv)
	}
}

// T-252: 月ごとの表と、知らない表は、丸ごと載せない
func TestReplaceAllRefusesTablesThatAreNotMasterTables(t *testing.T) {
	for _, name := range []string{"sales_daily", "unknown"} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeBigQuery{outputRows: 2}
			if _, err := newDestination(t, fake).ReplaceAll(context.Background(), warehouse.Table{Name: name}, strings.NewReader("x\n")); err == nil {
				t.Fatal("断られませんでした")
			}
			if got := fake.received(); got.createCalls != 0 || got.csv != "" {
				t.Errorf("断るのに、BigQuery を呼びました: 表を作る依頼 %d 回、CSV %q", got.createCalls, got.csv)
			}
		})
	}
}
