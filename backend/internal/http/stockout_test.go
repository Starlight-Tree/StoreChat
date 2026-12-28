package http_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"storechat/internal/analytics"
	"storechat/internal/chat"
)

// T-686: チャットの答えは、view ごとに、入る欄が 1 つ。商品は 5 件まで、件数は全部（docs/adr/0081-ask-about-stockout-risk.md）
func TestStockoutRiskAnswersCarryOneViewAtATime(t *testing.T) {
	item := analytics.StockoutItem{ReorderRow: analytics.ReorderRow{
		StoreID: 3, StoreName: "名古屋栄店", ProductID: 40, ProductName: "歯ブラシ", Stock: 8, OnOrder: 5, LostSales: 9360, StockoutRisk: 0.997,
		RiskFrom: day("2026-12-01"), NextDelivery: day("2026-12-02"), NextOrderableDelivery: day("2026-12-03"), Forecast: []float64{30.2, 29.5}, Arrivals: []int{0, 5},
	}, Category: "日用品", OrderBy: day("2026-12-02"), Reason: analytics.MissedDelivery, MissedUnits: 61, MissedOn: day("2026-11-30"), WeekUnits: 23, UsualUnits: 28.7}
	quiet := item
	quiet.OnOrder, quiet.Arrivals, quiet.MissedUnits, quiet.MissedOn, quiet.Reason = 0, []int{0, 0}, 0, day("0001-01-01"), analytics.LittleMargin
	items := []analytics.StockoutItem{item, quiet, quiet, quiet, quiet, quiet}

	for view, field := range map[analytics.StockoutView]string{analytics.ByProduct: "items", analytics.ByReason: "reasons", analytics.ByStore: "stores", analytics.ByDeadline: "deadlines"} {
		f := newFake()
		f.answer = &chat.Reply{Outcome: chat.Answered, Message: "答え", Report: analytics.StockoutRiskReport{AsOf: day("2026-11-30"), View: view, Items: items}}
		got := send(f.server(), http.MethodPost, "/chat", `{"question":"切れるおそれが高い商品は？"}`)
		var body struct {
			Result map[string]any `json:"result"`
		}
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || got.Code != http.StatusOK {
			t.Fatalf("%s: %d %s %v", view, got.Code, got.Body, err)
		}
		if body.Result["kind"] != "stockout_risk" || body.Result["view"] != string(view) || body.Result["total"] != 6.0 || body.Result["as_of"] != "2026-11-30" || body.Result["store_name"] != nil {
			t.Errorf("%s: %v", view, body.Result)
		}
		for _, name := range []string{"items", "reasons", "stores", "deadlines"} {
			if _, in := body.Result[name]; in != (name == field) {
				t.Errorf("%s: %s が入るか = %v", view, name, in)
			}
		}
		switch view {
		case analytics.ByProduct:
			rows := body.Result["items"].([]any)
			first, second := rows[0].(map[string]any), rows[1].(map[string]any)
			if len(rows) != 5 || first["expected_units"] != 59.7 || first["until"] != "2026-12-02" || first["arrives_on"] != "2026-12-02" || first["missed_units"] != 61.0 || first["missed_on"] != "2026-11-30" {
				t.Errorf("商品: %d 件 %v", len(rows), first)
			}
			if second["arrives_on"] != nil || second["missed_on"] != nil { // 無い日付は、入れない
				t.Errorf("届く予定も、届かなかった発注も無い商品: %v", second)
			}
		case analytics.ByReason:
			reason := body.Result["reasons"].([]any)[0].(map[string]any)
			if reason["reason"] != "missed_delivery" || reason["count"] != 1.0 || reason["example"].(map[string]any)["product_name"] != "歯ブラシ" {
				t.Errorf("理由: %v", reason)
			}
		case analytics.ByStore:
			if store := body.Result["stores"].([]any)[0].(map[string]any); store["store_name"] != "名古屋栄店" || store["count"] != 6.0 || store["lost_sales"] != 56160.0 {
				t.Errorf("店舗: %v", store)
			}
		case analytics.ByDeadline:
			if deadline := body.Result["deadlines"].([]any)[0].(map[string]any); deadline["order_by"] != "2026-12-02" || deadline["deliveries"].([]any)[0] != "2026-12-03" || deadline["count"] != 6.0 {
				t.Errorf("期限: %v", deadline)
			}
		}
	}
}
