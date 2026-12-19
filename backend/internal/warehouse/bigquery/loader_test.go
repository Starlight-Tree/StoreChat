package bigquery_test

import (
	"context"
	"encoding/json"
	"io"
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

// fakeURILoad は、gs:// の場所を載せる依頼を覚える、BigQuery の偽のサーバー。
type fakeURILoad struct {
	t          *testing.T
	outputRows int64
	jobFailure map[string]any

	mu      sync.Mutex
	dataset string // 表を作る依頼のデータセット
	table   tableRequest
	job     struct {
		Configuration struct {
			Load struct {
				DestinationTable struct {
					DatasetID string `json:"datasetId"`
					TableID   string `json:"tableId"`
				} `json:"destinationTable"`
				SourceURIs        []string `json:"sourceUris"`
				SourceFormat      string   `json:"sourceFormat"`
				SkipLeadingRows   string   `json:"skipLeadingRows"`
				WriteDisposition  string   `json:"writeDisposition"`
				CreateDisposition string   `json:"createDisposition"`
			} `json:"load"`
		} `json:"configuration"`
	}
}

func (f *fakeURILoad) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	datasets := "/projects/" + project + "/datasets/"
	switch {
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, datasets) && strings.HasSuffix(r.URL.Path, "/tables"):
		f.dataset = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, datasets), "/tables")
		if err := json.NewDecoder(r.Body).Decode(&f.table); err != nil {
			f.t.Errorf("表を作る依頼を読めません: %v", err)
		}
		_, _ = io.WriteString(w, `{}`)
		return
	case r.Method == http.MethodPost && r.URL.Path == "/projects/"+project+"/jobs":
		if err := json.NewDecoder(r.Body).Decode(&f.job); err != nil {
			f.t.Errorf("読み込みの依頼を読めません: %v", err)
		}
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/projects/"+project+"/jobs/"):
	default:
		f.t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	status := map[string]any{"state": "DONE"}
	if f.jobFailure != nil {
		status["errorResult"] = f.jobFailure
		status["errors"] = []any{f.jobFailure}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jobReference": map[string]any{"projectId": project, "jobId": "job-1", "location": "asia-northeast1"},
		"status":       status,
		"statistics":   map[string]any{"load": map[string]any{"outputRows": strconv.FormatInt(f.outputRows, 10)}},
	})
}

func newLoader(t *testing.T, fake *fakeURILoad) *bigquery.Loader {
	t.Helper()
	fake.t = t
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := bq.NewClient(context.Background(), project, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return bigquery.NewLoader(client)
}

func loadFile(t *testing.T, fake *fakeURILoad, name, uri string) (int64, error) {
	t.Helper()
	table, err := warehouse.ParseTable(name)
	if err != nil {
		t.Fatal(err)
	}
	var month warehouse.Month
	if !table.Whole {
		if month, err = warehouse.ParseMonth("2026-09"); err != nil {
			t.Fatal(err)
		}
	}
	return newLoader(t, fake).LoadFile(context.Background(), table, month, uri)
}

// T-316: ファイルの場所を渡し、システムのデータセットの、その月の区切りを上書きする。見出しは飛ばし、表は月の区切りつきで作る
func TestLoadFileOverwritesTheMonthFromTheLocation(t *testing.T) {
	const uri = "gs://landing/pos/sales_daily/2026-09.csv"
	fake := &fakeURILoad{outputRows: 2}

	rows, err := loadFile(t, fake, "sales_daily", uri)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Errorf("載った行数: %d（期待は 2）", rows)
	}
	if fake.dataset != "storechat_raw_pos" || fake.table.TableReference.TableID != "sales_daily" {
		t.Errorf("作った表: %s %+v", fake.dataset, fake.table.TableReference)
	}
	if fake.table.TimePartitioning.Type != "MONTH" || fake.table.TimePartitioning.Field != "day_date" {
		t.Errorf("表の区切り: %+v", fake.table.TimePartitioning)
	}
	load := fake.job.Configuration.Load
	if load.DestinationTable.DatasetID != "storechat_raw_pos" || load.DestinationTable.TableID != "sales_daily$202609" {
		t.Errorf("載せた先: %+v", load.DestinationTable)
	}
	if len(load.SourceURIs) != 1 || load.SourceURIs[0] != uri {
		t.Errorf("ファイルの場所: %v", load.SourceURIs)
	}
	if load.SourceFormat != "CSV" || load.SkipLeadingRows != "1" {
		t.Errorf("形: %q、飛ばす行: %q（期待は CSV と 1）", load.SourceFormat, load.SkipLeadingRows)
	}
	if load.WriteDisposition != "WRITE_TRUNCATE" || load.CreateDisposition != "CREATE_NEVER" {
		t.Errorf("載せ方: %q %q", load.WriteDisposition, load.CreateDisposition)
	}
}

// T-317: 一覧の表は、月の区切りを付けず、表を丸ごと上書きする。表は区切りなしで作る
func TestLoadFileOverwritesAWholeListTable(t *testing.T) {
	for name, dataset := range map[string]string{
		"stores": "storechat_raw_pos", "products": "storechat_raw_pos", "categories": "storechat_raw_pos",
		"regions": "storechat_raw_pos", "members": "storechat_raw_members",
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeURILoad{outputRows: 1}
			if _, err := loadFile(t, fake, name, "gs://landing/x/all.csv"); err != nil {
				t.Fatal(err)
			}
			if fake.dataset != dataset || fake.table.TimePartitioning.Type != "" {
				t.Errorf("作った表: %s、区切り %+v", fake.dataset, fake.table.TimePartitioning)
			}
			load := fake.job.Configuration.Load
			if load.DestinationTable.DatasetID != dataset || load.DestinationTable.TableID != name {
				t.Errorf("載せた先: %+v（期待は %s の %s）", load.DestinationTable, dataset, name)
			}
		})
	}
}

// T-318: 載せるのが失敗で終わったら、BigQuery の理由を付けたエラーを返す
func TestLoadFileReturnsTheBigQueryReason(t *testing.T) {
	fake := &fakeURILoad{jobFailure: map[string]any{"reason": "invalid", "message": "CSV の列が足りません"}}
	_, err := loadFile(t, fake, "sales_daily", "gs://landing/pos/sales_daily/2026-09.csv")
	if err == nil || !strings.Contains(err.Error(), "CSV の列が足りません") {
		t.Errorf("エラー: %v", err)
	}
}
