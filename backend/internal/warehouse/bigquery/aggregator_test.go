package bigquery_test

import (
	"context"
	"encoding/json"
	"errors"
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

const mart = "storechat_mart" // 集計のデータセット。明細のデータセットは dataset（storechat_raw）

// queryRequest は、偽のサーバーが受け取った、問い合わせのジョブの依頼。
type queryRequest struct {
	Configuration struct {
		Query struct {
			Query            string `json:"query"`
			UseLegacySQL     *bool  `json:"useLegacySql"`
			DestinationTable struct {
				DatasetID string `json:"datasetId"`
				TableID   string `json:"tableId"`
			} `json:"destinationTable"`
			DefaultDataset struct {
				DatasetID string `json:"datasetId"`
			} `json:"defaultDataset"`
			WriteDisposition   string `json:"writeDisposition"`
			CreateDisposition  string `json:"createDisposition"`
			MaximumBytesBilled string `json:"maximumBytesBilled"`
			QueryParameters    []struct {
				Name          string `json:"name"`
				ParameterType struct {
					Type string `json:"type"`
				} `json:"parameterType"`
				ParameterValue struct {
					Value string `json:"value"`
				} `json:"parameterValue"`
			} `json:"queryParameters"`
		} `json:"query"`
	} `json:"configuration"`
}

// fakeQueryServer は、BigQuery の代わりの偽のサーバー（ADR-0042）。表を作る依頼と、問い合わせのジョブを受け、決めた答えを返す。
type fakeQueryServer struct {
	t           *testing.T
	tableExists bool           // 表を作る依頼に「もうある」と答える
	jobFailure  map[string]any // 問い合わせのジョブが、失敗で終わるときの理由

	mu          sync.Mutex
	createCalls int
	table       tableRequest
	query       queryRequest
	queryCalls  int
}

func (f *fakeQueryServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	jobReference := map[string]any{"projectId": project, "jobId": "job-1", "location": "asia-northeast1"}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/projects/"+project+"/datasets/"+mart+"/tables":
		f.createCalls++
		if err := json.NewDecoder(r.Body).Decode(&f.table); err != nil {
			f.t.Errorf("表を作る依頼を読めません: %v", err)
		}
		if f.tableExists {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":{"code":409,"message":"Already Exists: Table `+project+`:`+mart+`.agg_store_month","errors":[{"reason":"duplicate","message":"Already Exists"}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{}`)
	case r.Method == http.MethodPost && r.URL.Path == "/projects/"+project+"/jobs":
		f.queryCalls++
		if err := json.NewDecoder(r.Body).Decode(&f.query); err != nil {
			f.t.Errorf("問い合わせの依頼を読めません: %v", err)
		}
		f.writeJob(w, jobReference)
	case r.Method == http.MethodGet && r.URL.Path == "/projects/"+project+"/queries/job-1":
		_ = json.NewEncoder(w).Encode(map[string]any{"jobComplete": true, "jobReference": jobReference})
	case r.Method == http.MethodGet && r.URL.Path == "/projects/"+project+"/jobs/job-1":
		f.writeJob(w, jobReference)
	default:
		f.t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeQueryServer) writeJob(w http.ResponseWriter, jobReference map[string]any) {
	status := map[string]any{"state": "DONE"}
	if f.jobFailure != nil {
		status["errorResult"] = f.jobFailure
		status["errors"] = []any{f.jobFailure}
	}
	err := json.NewEncoder(w).Encode(map[string]any{"jobReference": jobReference, "status": status})
	if err != nil {
		f.t.Errorf("答えを書けません: %v", err)
	}
}

func newAggregator(t *testing.T, fake *fakeQueryServer) *bigquery.Aggregator {
	t.Helper()
	fake.t = t
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return bigquery.NewAggregator(client, dataset, mart)
}

func aggregateSeptember(t *testing.T, aggregator *bigquery.Aggregator) error {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return aggregator.Aggregate(context.Background(), warehouse.Aggregate{Name: "agg_store_month"}, month)
}

// T-257: 表が無いときは、月の区切りつきで作る。集計の SQL に、月の最初の日と次の月の最初の日を値で渡し、
// 結果で集計のデータセットの agg_store_month$202609 を上書きする。課金の上限を付ける
func TestAggregateCreatesTheMonthlyTableAndOverwritesTheMonthWithTheQueryResult(t *testing.T) {
	fake := &fakeQueryServer{}

	if err := aggregateSeptember(t, newAggregator(t, fake)); err != nil {
		t.Fatal(err)
	}

	// 表は、DB の集計テーブルと同じ列の順・型で、年月で月ごとに区切る
	table := fake.table
	if table.TableReference.DatasetID != mart || table.TableReference.TableID != "agg_store_month" {
		t.Errorf("作った表: %+v", table.TableReference)
	}
	if table.TimePartitioning.Type != "MONTH" || table.TimePartitioning.Field != "year_month" {
		t.Errorf("表の区切り: %+v（期待は year_month の月ごと）", table.TimePartitioning)
	}
	var columns []string
	for _, field := range table.Schema.Fields {
		columns = append(columns, field.Name+":"+field.Type)
	}
	const wantColumns = "year_month:DATE store_id:INTEGER sales_amount:INTEGER units:INTEGER customers:INTEGER " +
		"month_end_stock:INTEGER received:INTEGER stockout_item_days:INTEGER item_days:INTEGER stock_day_sum:INTEGER stock_days:INTEGER " +
		"visits:INTEGER visiting_members:INTEGER repeat_members:INTEGER member_amount:INTEGER"
	if strings.Join(columns, " ") != wantColumns {
		t.Errorf("表の列:\n%s\n期待:\n%s", strings.Join(columns, " "), wantColumns)
	}

	if fake.queryCalls != 1 {
		t.Fatalf("問い合わせの数: %d（期待は 1）", fake.queryCalls)
	}
	query := fake.query.Configuration.Query
	if query.DestinationTable.DatasetID != mart || query.DestinationTable.TableID != "agg_store_month$202609" {
		t.Errorf("結果を置いた先: %+v（期待は %s の agg_store_month$202609）", query.DestinationTable, mart)
	}
	if query.WriteDisposition != "WRITE_TRUNCATE" {
		t.Errorf("置き方: %q（期待は WRITE_TRUNCATE。同じ月を流し直すと、同じ結果になる）", query.WriteDisposition)
	}
	if query.CreateDisposition != "CREATE_NEVER" {
		t.Errorf("表の作り方: %q（期待は CREATE_NEVER。表は、問い合わせの前に作ってある）", query.CreateDisposition)
	}
	if query.UseLegacySQL == nil || *query.UseLegacySQL {
		t.Errorf("useLegacySql: %v（期待は false）", query.UseLegacySQL)
	}
	// 100 MiB。月で絞り忘れて、売上の全期間（約 107 MB）を読むと、課金されずに止まる
	if query.MaximumBytesBilled != "104857600" {
		t.Errorf("課金の上限: %q（期待は 104857600 バイト）", query.MaximumBytesBilled)
	}

	// 月の最初の日と次の月の最初の日は、SQL の文字に埋めず、値で渡す
	params := map[string]string{}
	for _, param := range query.QueryParameters {
		params[param.Name] = param.ParameterType.Type + " " + param.ParameterValue.Value
	}
	if params["start"] != "DATE 2026-09-01" || params["end"] != "DATE 2026-10-01" || len(params) != 2 {
		t.Errorf("渡した値: %v（期待は start が DATE 2026-09-01、end が DATE 2026-10-01）", params)
	}
	if !strings.Contains(query.Query, "@start") || !strings.Contains(query.Query, "@end") {
		t.Errorf("SQL が @start と @end を使っていません:\n%s", query.Query)
	}
	if strings.Contains(query.Query, "2026") {
		t.Errorf("SQL に日付が埋まっています:\n%s", query.Query)
	}
}

// T-257: 表がもうあるときも、失敗にせず、同じように、その月の区切りを上書きする
func TestAggregateOverwritesTheMonthOfAnExistingTable(t *testing.T) {
	fake := &fakeQueryServer{tableExists: true}

	if err := aggregateSeptember(t, newAggregator(t, fake)); err != nil {
		t.Fatal(err)
	}

	if fake.createCalls != 1 || fake.queryCalls != 1 {
		t.Errorf("表を作る依頼 %d 回、問い合わせ %d 回（期待はどちらも 1 回）", fake.createCalls, fake.queryCalls)
	}
	if got := fake.query.Configuration.Query.DestinationTable.TableID; got != "agg_store_month$202609" {
		t.Errorf("結果を置いた先: %q（期待は agg_store_month$202609）", got)
	}
}

// T-257: 知らない集計は、BigQuery を呼ばずに断る
func TestAggregateRefusesAnUnknownAggregateWithoutCallingBigQuery(t *testing.T) {
	fake := &fakeQueryServer{}
	aggregator := newAggregator(t, fake)
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	err = aggregator.Aggregate(context.Background(), warehouse.Aggregate{Name: "agg_unknown"}, month)
	if err == nil || !strings.Contains(err.Error(), "agg_unknown") {
		t.Errorf("エラー: %v（期待は、集計の名前を付けた断り）", err)
	}
	if fake.createCalls != 0 || fake.queryCalls != 0 {
		t.Errorf("表を作る依頼 %d 回、問い合わせ %d 回（期待はどちらも 0 回）", fake.createCalls, fake.queryCalls)
	}
}

// T-258: 問い合わせが失敗で終わったら、BigQuery の理由を付けたエラーを返す。課金の上限を超えたときも同じ
func TestAggregateReturnsTheBigQueryReasonWhenTheQueryFails(t *testing.T) {
	const message = "Query exceeded limit for bytes billed: 104857600. 150994944 or higher required."
	fake := &fakeQueryServer{jobFailure: map[string]any{"reason": "bytesBilledLimitExceeded", "message": message}}

	err := aggregateSeptember(t, newAggregator(t, fake))

	if err == nil {
		t.Fatal("問い合わせが失敗したのに、成功を返しました")
	}
	var bqErr *bq.Error
	if !errors.As(err, &bqErr) || bqErr.Reason != "bytesBilledLimitExceeded" {
		t.Errorf("元の理由を辿れません: %v", err)
	}
	if !strings.Contains(err.Error(), message) {
		t.Errorf("エラー: %v（期待は、BigQuery の理由の文を含む）", err)
	}
}

// T-351: 問い合わせに、既定のデータセットを指定しない。SQL の表は、データセットを付けて書くので要らない
func TestAggregateSetsNoDefaultDataset(t *testing.T) {
	fake := &fakeQueryServer{}

	if err := aggregateSeptember(t, newAggregator(t, fake)); err != nil {
		t.Fatal(err)
	}

	if got := fake.query.Configuration.Query.DefaultDataset.DatasetID; got != "" {
		t.Errorf("既定のデータセット: %q（期待は指定なし。使っていないデータセットを参照しない）", got)
	}
}
