package http_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// T-478: 店長の要求は、在庫の推移の入口でも、担当の店舗の制限が部品の呼び出しまで届く。店舗と商品の番号は、そのまま部品に渡る（docs/adr/0065-stock-trend.md）
func TestStockTrendEntrancePassesTheCallerAndThePairOn(t *testing.T) {
	f := newFake()
	f.store = &access.Store{ID: 3, Name: "新宿店"}
	got := send(f.server(), http.MethodGet, "/inventory/stock-trend?store_id=3&product_id=101", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if store := f.stores["trend"]; store == nil || *store != 3 {
		t.Errorf("担当の店舗の制限が届いていません: %v", store)
	}
	if f.trendPair != [2]int{3, 101} {
		t.Errorf("店舗と商品の番号が届いていません: %v", f.trendPair)
	}
}

// T-478: 番号がない・形が誤る（400）ときは、部品を呼ばない。ほかの店舗（403）・組がない・出せない（404）は、決まった本文
func TestStockTrendEntranceAnswersWithTheSpecifiedErrors(t *testing.T) {
	cases := []struct {
		name, target, body string
		err                error
		status             int
		called             bool
	}{
		{"商品の番号がない", "/inventory/stock-trend?store_id=1", `{"code":"invalid_request","message":"送った内容に誤りがあります。"}`, nil, http.StatusBadRequest, false},
		{"形の誤った店舗", "/inventory/stock-trend?store_id=abc&product_id=101", `{"code":"invalid_request","message":"送った内容に誤りがあります。"}`, nil, http.StatusBadRequest, false},
		{"ほかの店舗", "/inventory/stock-trend?store_id=2&product_id=101", `{"code":"forbidden","message":"見られるのは、担当の店舗のデータだけです。"}`, access.ErrForbidden, http.StatusForbidden, true},
		{"組がない", "/inventory/stock-trend?store_id=1&product_id=999", `{"code":"not_found","message":"その店舗と商品の在庫はありません。"}`, analytics.ErrNoItem, http.StatusNotFound, true},
		{"在庫か予測がない", "/inventory/stock-trend?store_id=1&product_id=101", `{"code":"not_found","message":"在庫の推移を出せません。在庫と予測が、まだそろっていません。"}`, analytics.ErrNoOutlook, http.StatusNotFound, true},
	}
	for _, c := range cases {
		f := newFake()
		f.trendErr = c.err
		got := send(f.server(), http.MethodGet, c.target, "")
		if _, called := f.stores["trend"]; got.Code != c.status || strings.TrimSpace(got.Body.String()) != c.body || called != c.called {
			t.Errorf("%s: 得た %d %s（呼ばれた: %v）", c.name, got.Code, got.Body, called)
		}
	}
}

// T-478 T-494 T-498: 在庫の推移は、今日の数・直近の在庫（日付・終わりの在庫・入庫の数）・予測・日ごとの発注点・発注済みの数・
// 次に発注できる入庫・日ごとの届く数・欠品のリスク・段階・おそれが出る日を、仕様の名前で返す。並びは空でも null にしない。
// おそれが出る日が無ければ null
func TestStockTrendEntranceReturnsTheTrend(t *testing.T) {
	f := newFake()
	f.trend = analytics.StockTrend{
		AsOf: day("2026-11-30"), StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1,
		NextDelivery: day("2026-12-02"), ReorderPoint: 7.3, Below: true, Shortfall: 7, StockoutExpected: true, LostSales: 600,
		History:  []analytics.StockDay{{Day: day("2026-11-29"), Stock: 9, Received: 6, Sold: 5}, {Day: day("2026-11-30"), Stock: 1}},
		Forecast: []float64{4}, ReorderPoints: []float64{7.3, 0}, OnOrder: 6, NextOrderableDelivery: day("2026-12-05"), Arrivals: []int{6},
		StockoutRisk: 0.62, RiskTier: analytics.RiskHigh, RiskFrom: day("2026-12-02"),
	}
	got := send(f.server(), http.MethodGet, "/inventory/stock-trend?store_id=3&product_id=101", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	const want = `{"as_of":"2026-11-30","store_id":3,"store_name":"池袋店","product_id":101,"product_name":"牛乳 1L","stock":1,
		"next_delivery":"2026-12-02","reorder_point":7.3,"below_reorder_point":true,"shortfall":7,"stockout_expected":true,"lost_sales":600,
		"history":[{"day":"2026-11-29","stock":9,"received":6,"sold":5},{"day":"2026-11-30","stock":1,"received":0,"sold":0}],
		"forecast_daily":[4],"reorder_point_daily":[7.3,0],"on_order":6,"next_orderable_delivery":"2026-12-05","arrivals_daily":[6],
		"stockout_risk":0.62,"risk_tier":"high","risk_from":"2026-12-02"}`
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

	f = newFake()
	f.trend = analytics.StockTrend{AsOf: day("2026-11-30"), NextDelivery: day("2026-12-01"), NextOrderableDelivery: day("2026-12-04"), RiskTier: analytics.RiskNone}
	got = send(f.server(), http.MethodGet, "/inventory/stock-trend?store_id=3&product_id=101", "")
	for _, field := range []string{`"history":[]`, `"forecast_daily":[]`, `"reorder_point_daily":[]`, `"arrivals_daily":[]`, `"risk_tier":"none"`, `"risk_from":null`} {
		if !strings.Contains(got.Body.String(), field) {
			t.Errorf("空の推移で、%s になっていません: %s", field, got.Body)
		}
	}
}
