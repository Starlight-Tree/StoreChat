package http_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

func day(value string) time.Time {
	d, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return d
}

// T-405: 店長の要求は、欠品の見込みの入口でも、担当の店舗の制限が部品の呼び出しまで届く。店舗の指定は、そのまま部品に渡る（docs/adr/0052-stock-outlook.md）
func TestOutlookEntrancePassesTheCallerAndTheStoreOn(t *testing.T) {
	f := newFake()
	f.store = &access.Store{ID: 3, Name: "新宿店"}
	got := send(f.server(), http.MethodGet, "/inventory/outlook?store_id=3", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if store := f.stores["outlook"]; store == nil || *store != 3 {
		t.Errorf("担当の店舗の制限が届いていません: %v", store)
	}
	if f.outlookStore == nil || *f.outlookStore != 3 {
		t.Errorf("店舗の指定が届いていません: %v", f.outlookStore)
	}

	f = newFake()
	send(f.server(), http.MethodGet, "/inventory/outlook", "")
	if f.outlookStore != nil {
		t.Errorf("指定がないのに、店舗が渡っています: %d", *f.outlookStore)
	}
}

// T-406: 形の誤った店舗の指定は 400 で、部品を呼ばない。ほかの店舗の指定（403）と、出せないとき（404）は、決まった本文
func TestOutlookEntranceAnswersWithTheSpecifiedErrors(t *testing.T) {
	cases := []struct {
		name, target, body string
		err                error
		status             int
		called             bool
	}{
		{"形の誤った店舗", "/inventory/outlook?store_id=abc", `{"code":"invalid_request","message":"送った内容に誤りがあります。"}`, nil, http.StatusBadRequest, false},
		{"ほかの店舗", "/inventory/outlook?store_id=2", `{"code":"forbidden","message":"見られるのは、担当の店舗のデータだけです。"}`, access.ErrForbidden, http.StatusForbidden, true},
		{"在庫か予測がない", "/inventory/outlook", `{"code":"not_found","message":"欠品の見込みを出せません。在庫と予測が、まだそろっていません。"}`, analytics.ErrNoOutlook, http.StatusNotFound, true},
	}
	for _, c := range cases {
		f := newFake()
		f.outlookErr = c.err
		got := send(f.server(), http.MethodGet, c.target, "")
		if _, called := f.stores["outlook"]; got.Code != c.status || strings.TrimSpace(got.Body.String()) != c.body || called != c.called {
			t.Errorf("%s: 得た %d %s（呼ばれた: %v）", c.name, got.Code, got.Body, called)
		}
	}
}

// T-401: 欠品の見込みは、日付・件数・行を、仕様の名前で返す
func TestOutlookEntranceReturnsTheRows(t *testing.T) {
	f := newFake()
	f.outlook = analytics.OutlookReport{AsOf: day("2026-11-30"), Total: 2, Rows: []analytics.OutlookRow{{
		StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, NextDelivery: day("2026-12-02"),
		ExpectedUnits: 4, Shortage: 3, RunsOutOn: day("2026-12-01"),
	}}}
	got := send(f.server(), http.MethodGet, "/inventory/outlook", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	const want = `{"as_of":"2026-11-30","total":2,"rows":[{"store_id":3,"store_name":"池袋店","product_id":101,"product_name":"牛乳 1L",
		"stock":1,"next_delivery":"2026-12-02","expected_units":4,"shortage":3,"runs_out_on":"2026-12-01"}]}`
	var gotJSON, wantJSON any
	if err := json.Unmarshal(got.Body.Bytes(), &gotJSON); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotJSON, wantJSON) {
		t.Errorf("得た: %s\n期待: %s", got.Body, want)
	}
}
