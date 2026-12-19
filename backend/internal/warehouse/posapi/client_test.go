package posapi_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/posapi"
)

const salesCSV = "day_date,store_id,product_id,units,price,sales_amount,on_promotion\n2026-09-01,1,101,10,200,2000,false\n"

// fakePOS は、レジの代わりの偽のサーバー。依頼ごとの答えを、順に決められる。
type fakePOS struct {
	t *testing.T

	mu         sync.Mutex
	createCode []int    // 依頼への答え（尽きたら 202）
	states     []string // 状態の確認への答え（processing・failed・done。尽きたら done）
	download   []int    // ダウンロードの答え（尽きたら 200）
	requests   []string // 受け取った依頼
	bodies     []string // 作成の依頼の本文
}

func next[T any](queue *[]T, fallback T) T {
	if len(*queue) == 0 {
		return fallback
	}
	value := (*queue)[0]
	*queue = (*queue)[1:]
	return value
}

func (f *fakePOS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/exports":
		body, _ := io.ReadAll(r.Body)
		f.bodies = append(f.bodies, strings.TrimSpace(string(body)))
		if code := next(&f.createCode, http.StatusAccepted); code != http.StatusAccepted {
			w.WriteHeader(code)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"7"}`)
	case r.URL.Path == "/exports/7":
		switch state := next(&f.states, "done"); state {
		case "done":
			_, _ = io.WriteString(w, `{"status":"done","rows":1,"sums":{"units":10,"sales_amount":2000},"url":"/downloads/7"}`)
		case "error":
			w.WriteHeader(http.StatusBadGateway)
		default:
			_ = json.NewEncoder(w).Encode(map[string]string{"status": state})
		}
	case r.URL.Path == "/downloads/7":
		if code := next(&f.download, http.StatusOK); code != http.StatusOK {
			w.WriteHeader(code)
			return
		}
		var content bytes.Buffer
		zipped := gzip.NewWriter(&content)
		_, _ = io.WriteString(zipped, salesCSV)
		_ = zipped.Close()
		_, _ = w.Write(content.Bytes())
	case r.URL.Path == "/period":
		_, _ = io.WriteString(w, `{"first_day":"2023-12-01","last_day":"2026-11-30"}`)
	default:
		f.t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

// newClient は、偽のサーバーにつなぐ。待つ代わりに、待った長さを覚える。
func newClient(t *testing.T, fake *fakePOS) (*posapi.Client, *[]time.Duration) {
	t.Helper()
	fake.t = t
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := posapi.New(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	client.Sleep = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	return client, &waits
}

func export(t *testing.T, client *posapi.Client) ([]byte, warehouse.Manifest, error) {
	t.Helper()
	table, err := warehouse.ParseTable("sales_daily")
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return client.Export(context.Background(), table, month)
}

// memory は、置き場の代わり。
type memory map[string]string

func (m memory) Put(_ context.Context, name string, content []byte) error {
	m[name] = string(content)
	return nil
}

// T-344: 作成を依頼し、間を空けて出来たかを聞き、受け取って gzip を解き、置き場にファイルと送り状を置く
func TestReceiveAsksPollsDownloadsAndPuts(t *testing.T) {
	fake := &fakePOS{states: []string{"processing", "processing"}}
	client, waits := newClient(t, fake)
	table, _ := warehouse.ParseTable("sales_daily")
	month, _ := warehouse.ParseMonth("2026-09")
	landing := memory{}

	if err := warehouse.ReceiveAll(context.Background(), client, landing, []warehouse.Task{{Table: table, Month: month}}, 1); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /exports", "GET /exports/7", "GET /exports/7", "GET /exports/7", "GET /downloads/7"}
	if !slices.Equal(fake.requests, want) {
		t.Errorf("依頼の順: %v", fake.requests)
	}
	if fake.bodies[0] != `{"table":"sales_daily","from":"2026-09-01","to":"2026-09-30"}` {
		t.Errorf("依頼の本文: %s", fake.bodies[0])
	}
	if len(*waits) != 2 || (*waits)[0] <= 0 {
		t.Errorf("間: %v", *waits)
	}
	if landing["pos/sales_daily/2026-09.csv"] != salesCSV {
		t.Errorf("置いたファイル: %q", landing["pos/sales_daily/2026-09.csv"])
	}
	if got := landing["pos/sales_daily/2026-09.manifest.json"]; got != `{"rows":1,"sums":{"sales_amount":2000,"units":10}}`+"\n" {
		t.Errorf("送り状: %q", got)
	}
}

// T-346: 5xx は、決めた回数まで、間を広げてやり直す。4xx はやり直さない
func TestExportRetriesServerErrorsButNotClientErrors(t *testing.T) {
	fake := &fakePOS{createCode: []int{500, 503}}
	client, waits := newClient(t, fake)
	if _, _, err := export(t, client); err != nil {
		t.Fatal(err)
	}
	if len(*waits) != 2 || (*waits)[1] <= (*waits)[0] {
		t.Errorf("間を広げていません: %v", *waits)
	}

	always := &fakePOS{createCode: []int{500, 500, 500, 500, 500, 500, 500, 500}}
	client, _ = newClient(t, always)
	if _, _, err := export(t, client); err == nil {
		t.Error("成功になりました")
	}
	if len(always.requests) != client.Attempts {
		t.Errorf("依頼の回数: %d（期待は %d）", len(always.requests), client.Attempts)
	}

	refused := &fakePOS{createCode: []int{400, 400}}
	client, _ = newClient(t, refused)
	if _, _, err := export(t, client); err == nil || len(refused.requests) != 1 {
		t.Errorf("4xx: %v、依頼 %d 回", err, len(refused.requests))
	}
}

// T-346: URL の期限切れ（410）と、作成の「失敗」は、依頼からやり直す（回数の上限は同じ）
func TestExportStartsOverWhenTheLinkExpiredOrTheExportFailed(t *testing.T) {
	for name, fake := range map[string]*fakePOS{
		"410": {download: []int{410}},
		"失敗":  {states: []string{"failed"}},
	} {
		client, _ := newClient(t, fake)
		if _, manifest, err := export(t, client); err != nil || manifest.Rows != 1 {
			t.Errorf("%s: %v %+v", name, err, manifest)
		}
		if len(fake.bodies) != 2 {
			t.Errorf("%s: 依頼の回数 %d（期待は 2）", name, len(fake.bodies))
		}
	}

	failing := &fakePOS{states: []string{"failed", "failed", "failed", "failed", "failed", "failed", "failed", "failed"}}
	client, _ := newClient(t, failing)
	if _, _, err := export(t, client); err == nil || len(failing.bodies) != client.Attempts {
		t.Errorf("失敗が続く: %v、依頼 %d 回", err, len(failing.bodies))
	}
}

// T-346: 決めた時間を過ぎても出来なければ、失敗にする。接続の失敗もやり直す
func TestExportGivesUpAfterTheTimeLimit(t *testing.T) {
	processing := slices.Repeat([]string{"processing"}, 10000)
	client, waits := newClient(t, &fakePOS{states: processing})
	client.Timeout = time.Minute
	if _, _, err := export(t, client); err == nil {
		t.Fatal("成功になりました")
	}
	var total time.Duration
	for _, wait := range *waits {
		total += wait
	}
	if total < time.Minute || total > 2*time.Minute {
		t.Errorf("待った長さ: %s", total)
	}

	gone, err := posapi.New("http://127.0.0.1:1", http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	tries := 0
	gone.Sleep = func(context.Context, time.Duration) error { tries++; return nil }
	if _, _, err := export(t, gone); err == nil || tries != gone.Attempts-1 {
		t.Errorf("接続の失敗: %v、待った回数 %d", err, tries)
	}
}

// T-348: レジのデータがある期間を読む
func TestPeriodReadsTheFirstAndLastMonth(t *testing.T) {
	client, _ := newClient(t, &fakePOS{})
	first, last, err := client.Period(context.Background())
	if err != nil || first.String() != "2023-12" || last.String() != "2026-11" {
		t.Errorf("期間: %s %s %v", first, last, err)
	}
}
