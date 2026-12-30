package http_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"storechat/internal/analytics"
)

// T-763: 過去の発注の日は、仕様の名前（order_days）で返す。1 つも無ければ、項目ごと省く（docs/adr/0091-past-order-points.md）
func TestStockTrendEntranceReturnsTheOrderDays(t *testing.T) {
	f := newFake()
	f.trend = analytics.StockTrend{
		AsOf: day("2026-11-30"), NextDelivery: day("2026-12-01"), NextOrderableDelivery: day("2026-12-04"), RiskTier: analytics.RiskNone,
		OrderDays: []analytics.OrderDay{{Day: day("2026-11-26"), NextOrderDay: day("2026-11-30"), ReorderPoint: 16, ReorderLine: 7, SafetyStock: 4, StockWithOnOrder: 10}},
	}
	got := send(f.server(), http.MethodGet, "/inventory/stock-trend?store_id=2&product_id=101", "")
	var body map[string]any
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	want := []any{map[string]any{"day": "2026-11-26", "next_order_day": "2026-11-30", "reorder_point": 16.0, "reorder_line": 7.0, "safety_stock": 4.0, "stock_with_on_order": 10.0}}
	if !reflect.DeepEqual(body["order_days"], want) {
		t.Errorf("得た: %v\n期待: %v", body["order_days"], want)
	}

	f.trend.OrderDays = nil
	if got := send(f.server(), http.MethodGet, "/inventory/stock-trend?store_id=2&product_id=101", ""); strings.Contains(got.Body.String(), "order_days") {
		t.Errorf("無いのに、項目が出ています: %s", got.Body)
	}
}
