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
		got := send(f.server(), http.MethodPost, "/chat", `{"question":"欠品リスクが高い商品は？"}`)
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

// T-714: 「なぜ？」の答えには、機会ロスの大きい順に 3 件までの、1 件ずつの理由が入る。切れる日は、届く予定があっても切れる商品に付き、切れない商品には付かない
// （docs/adr/0084-verified-questions.md）
func TestStockoutReasonsCarryTheTopItems(t *testing.T) {
	item := func(name string, stock int, reason analytics.StockoutReason) analytics.StockoutItem {
		return analytics.StockoutItem{ReorderRow: analytics.ReorderRow{
			StoreID: 2, StoreName: "渋谷店", ProductID: 40, ProductName: name, Stock: stock, OnOrder: 116, NextDelivery: day("2026-12-02"), NextOrderableDelivery: day("2026-12-05"),
			Forecast: []float64{30, 30, 30, 30}, Arrivals: []int{0, 116, 0, 0},
		}, OrderBy: day("2026-12-04"), Reason: reason}
	}
	items := []analytics.StockoutItem{item("歯ブラシ", 20, analytics.MissedDelivery), item("乾電池", 40, analytics.LittleMargin), item("絆創膏", 3, analytics.MissedDelivery), item("スポンジ", 1, analytics.LittleMargin)}
	ask := func(items []analytics.StockoutItem, view analytics.StockoutView) map[string]any {
		t.Helper()
		f := newFake()
		f.answer = &chat.Reply{Outcome: chat.Answered, Message: "答え", Report: analytics.StockoutRiskReport{AsOf: day("2026-11-30"), View: view, Items: items}}
		var body struct {
			Result map[string]any `json:"result"`
		}
		got := send(f.server(), http.MethodPost, "/chat", `{"question":"欠品リスクが高いのはなぜ？"}`)
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || got.Code != http.StatusOK {
			t.Fatalf("%d %s %v", got.Code, got.Body, err)
		}
		return body.Result
	}

	top, _ := ask(items, analytics.ByReason)["top_reasons"].([]any)
	if len(top) != 3 {
		t.Fatalf("上の 3 件のはず: %v", top)
	}
	for i, want := range []struct {
		name, reason string
		runsOut      any
	}{{"歯ブラシ", "missed_delivery", "2026-12-01"}, {"乾電池", "little_margin", nil}, {"絆創膏", "missed_delivery", "2026-12-01"}} {
		got := top[i].(map[string]any)
		detail := got["item"].(map[string]any)
		if got["reason"] != want.reason || detail["product_name"] != want.name || detail["runs_out_on"] != want.runsOut {
			t.Errorf("%d 件目: %v（期待は %+v）", i+1, got, want)
		}
	}
	if few, _ := ask(items[:2], analytics.ByReason)["top_reasons"].([]any); len(few) != 2 {
		t.Errorf("2 件だけなら、2 件のはず: %v", few)
	}
	products := ask(items, analytics.ByProduct)
	if _, in := products["top_reasons"]; in {
		t.Error("商品の答えに、top_reasons は入らないはず")
	}
	if first := products["items"].([]any)[0].(map[string]any); first["runs_out_on"] != "2026-12-01" {
		t.Errorf("商品の答えにも、切れる日が付くはず: %v", first)
	}
}
