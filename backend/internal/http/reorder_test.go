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

// T-415: 店長の要求は、発注点の入口でも、担当の店舗の制限が部品の呼び出しまで届く。店舗の指定は、そのまま部品に渡る（docs/adr/0053-reorder-point.md）
func TestReorderEntrancePassesTheCallerAndTheStoreOn(t *testing.T) {
	f := newFake()
	f.store = &access.Store{ID: 3, Name: "新宿店"}
	got := send(f.server(), http.MethodGet, "/inventory/reorder-points?store_id=3", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if store := f.stores["reorder"]; store == nil || *store != 3 {
		t.Errorf("担当の店舗の制限が届いていません: %v", store)
	}
	if f.reorderStore == nil || *f.reorderStore != 3 {
		t.Errorf("店舗の指定が届いていません: %v", f.reorderStore)
	}

	f = newFake()
	send(f.server(), http.MethodGet, "/inventory/reorder-points", "")
	if f.reorderStore != nil {
		t.Errorf("指定がないのに、店舗が渡っています: %d", *f.reorderStore)
	}
}

// T-416: 形の誤った店舗の指定は 400 で、部品を呼ばない。ほかの店舗の指定（403）と、出せないとき（404）は、決まった本文
func TestReorderEntranceAnswersWithTheSpecifiedErrors(t *testing.T) {
	cases := []struct {
		name, target, body string
		err                error
		status             int
		called             bool
	}{
		{"形の誤った店舗", "/inventory/reorder-points?store_id=abc", `{"code":"invalid_request","message":"送った内容に誤りがあります。"}`, nil, http.StatusBadRequest, false},
		{"ほかの店舗", "/inventory/reorder-points?store_id=2", `{"code":"forbidden","message":"見られるのは、担当の店舗のデータだけです。"}`, access.ErrForbidden, http.StatusForbidden, true},
		{"在庫か予測がない", "/inventory/reorder-points", `{"code":"not_found","message":"発注点を出せません。在庫と予測が、まだそろっていません。"}`, analytics.ErrNoOutlook, http.StatusNotFound, true},
	}
	for _, c := range cases {
		f := newFake()
		f.reorderErr = c.err
		got := send(f.server(), http.MethodGet, c.target, "")
		if _, called := f.stores["reorder"]; got.Code != c.status || strings.TrimSpace(got.Body.String()) != c.body || called != c.called {
			t.Errorf("%s: 得た %d %s（呼ばれた: %v）", c.name, got.Code, got.Body, called)
		}
	}
}

// T-411 T-412 T-439 T-470 T-494 T-498 T-512 T-513: 発注点は、日付・件数（全部・欠品中・欠品リスクの段階ごと。入庫までに切れるは返さない）・
// 行（機会ロスの見込み・日ごとの発注点・発注済みの数・次に発注できる入庫・日ごとの届く数・欠品リスク・段階・おそれが出る日を含む）を、
// 仕様の名前で返す。おそれが出る日が無い行は null。欠品中の行の段階は out
func TestReorderEntranceReturnsTheRows(t *testing.T) {
	f := newFake()
	f.reorder = analytics.ReorderReport{AsOf: day("2026-11-30"), Total: 3, OutOfStock: 1, HighRisk: 1, MediumRisk: 0, LowRisk: 0,
		Rows: []analytics.ReorderRow{{
			StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, ReorderPoint: 7.3, Shortfall: 7,
			NextDelivery: day("2026-12-02"), StockoutExpected: true, LostSales: 600, History: []int{9, 5, 1}, Forecast: []float64{4},
			ReorderPoints: []float64{7.3, 0}, OnOrder: 6, NextOrderableDelivery: day("2026-12-05"), Arrivals: []int{6},
			StockoutRisk: 0.62, RiskTier: analytics.RiskHigh, RiskFrom: day("2026-12-02"),
		}, {
			StoreID: 3, StoreName: "池袋店", ProductID: 102, ProductName: "食パン", Stock: 8, ReorderPoint: 8.1, Shortfall: 1,
			NextDelivery: day("2026-12-01"), History: []int{8}, Forecast: []float64{3}, ReorderPoints: []float64{8.1, 0},
			NextOrderableDelivery: day("2026-12-02"), Arrivals: []int{0}, StockoutRisk: 0.01, RiskTier: analytics.RiskNone,
		}, {
			StoreID: 3, StoreName: "池袋店", ProductID: 103, ProductName: "緑茶 500ml", Stock: 0, ReorderPoint: 2.5, Shortfall: 3,
			NextDelivery: day("2026-12-01"), StockoutExpected: true, History: []int{0}, Forecast: []float64{2}, ReorderPoints: []float64{2.5, 0},
			NextOrderableDelivery: day("2026-12-02"), Arrivals: []int{0}, StockoutRisk: 1, RiskTier: analytics.RiskOut,
		}}}
	got := send(f.server(), http.MethodGet, "/inventory/reorder-points", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	const want = `{"as_of":"2026-11-30","total":3,"out_of_stock":1,"high_risk":1,"medium_risk":0,"low_risk":0,
		"rows":[{"store_id":3,"store_name":"池袋店","product_id":101,"product_name":"牛乳 1L",
		"stock":1,"reorder_point":7.3,"shortfall":7,"next_delivery":"2026-12-02","stockout_expected":true,"lost_sales":600,
		"stock_history":[9,5,1],"forecast_daily":[4],"reorder_point_daily":[7.3,0],
		"on_order":6,"next_orderable_delivery":"2026-12-05","arrivals_daily":[6],
		"stockout_risk":0.62,"risk_tier":"high","risk_from":"2026-12-02"},
		{"store_id":3,"store_name":"池袋店","product_id":102,"product_name":"食パン",
		"stock":8,"reorder_point":8.1,"shortfall":1,"next_delivery":"2026-12-01","stockout_expected":false,"lost_sales":0,
		"stock_history":[8],"forecast_daily":[3],"reorder_point_daily":[8.1,0],
		"on_order":0,"next_orderable_delivery":"2026-12-02","arrivals_daily":[0],
		"stockout_risk":0.01,"risk_tier":"none","risk_from":null},
		{"store_id":3,"store_name":"池袋店","product_id":103,"product_name":"緑茶 500ml",
		"stock":0,"reorder_point":2.5,"shortfall":3,"next_delivery":"2026-12-01","stockout_expected":true,"lost_sales":0,
		"stock_history":[0],"forecast_daily":[2],"reorder_point_daily":[2.5,0],
		"on_order":0,"next_orderable_delivery":"2026-12-02","arrivals_daily":[0],
		"stockout_risk":1,"risk_tier":"out","risk_from":null}],
		"top_risk":[],"top_out":[]}`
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

// T-698 T-699: 最初の画面用の、欠品リスクが高い組（発注の期限つき）と、欠品中の組も、行と同じ名前で返す。rows の行には、期限を入れない（docs/adr/0082-home-priority-items.md）
func TestReorderEntranceReturnsTheTopItems(t *testing.T) {
	milk := analytics.ReorderRow{StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, LostSales: 600, History: []int{5, 1},
		NextDelivery: day("2026-12-02"), NextOrderableDelivery: day("2026-12-05"), StockoutRisk: 0.62, RiskTier: analytics.RiskHigh, RiskFrom: day("2026-12-02")}
	tea := analytics.ReorderRow{StoreID: 1, StoreName: "新宿店", ProductID: 103, ProductName: "緑茶 500ml", LostSales: 400, History: []int{0},
		NextDelivery: day("2026-12-01"), NextOrderableDelivery: day("2026-12-02"), StockoutRisk: 1, RiskTier: analytics.RiskOut}
	f := newFake()
	f.reorder = analytics.ReorderReport{AsOf: day("2026-11-30"), Total: 2, OutOfStock: 1, HighRisk: 1, Rows: []analytics.ReorderRow{milk, tea},
		TopRisk: []analytics.StockoutItem{{ReorderRow: milk, OrderBy: day("2026-12-04")}}, TopOut: []analytics.ReorderRow{tea}}
	got := send(f.server(), http.MethodGet, "/inventory/reorder-points", "")
	var body struct {
		Rows    []map[string]any `json:"rows"`
		TopRisk []map[string]any `json:"top_risk"`
		TopOut  []map[string]any `json:"top_out"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || len(body.Rows) != 2 || len(body.TopRisk) != 1 || len(body.TopOut) != 1 {
		t.Fatalf("得た: %d %s（%v）", got.Code, got.Body, err)
	}
	if body.TopRisk[0]["order_by"] != "2026-12-04" {
		t.Errorf("発注の期限: %v", body.TopRisk[0]["order_by"])
	}
	delete(body.TopRisk[0], "order_by")
	if !reflect.DeepEqual(body.TopRisk[0], body.Rows[0]) || !reflect.DeepEqual(body.TopOut[0], body.Rows[1]) {
		t.Errorf("rows の行と違います: %s", got.Body)
	}
}
