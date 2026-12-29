package http_test

import (
	"net/http"
	"testing"
	"time"

	"storechat/internal/analytics"
)

// T-741: 在庫と予測を使う 4 つの返事に、在庫の最後の日が入る（docs/adr/0089-forecast-after-batch.md）。as_of は、予測を作った日のまま
func TestStockAnswersSayHowFarTheStockGoes(t *testing.T) {
	asOf, through := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	f := newFake()
	f.outlook = analytics.OutlookReport{AsOf: asOf, StockThrough: through}
	f.reorder = analytics.ReorderReport{AsOf: asOf, StockThrough: through}
	f.events = analytics.EventReport{AsOf: asOf, StockThrough: through}
	f.trend = analytics.StockTrend{AsOf: asOf, StockThrough: through, StoreID: 1, ProductID: 101}
	for _, target := range []string{"/inventory/outlook", "/inventory/reorder-points", "/inventory/event-deadlines", "/inventory/stock-trend?store_id=1&product_id=101"} {
		got := send(f.server(), http.MethodGet, target, "")
		if got.Code != http.StatusOK {
			t.Errorf("%s: %d %s", target, got.Code, got.Body)
			continue
		}
		if body := decode(t, got); body["as_of"] != "2026-12-11" || body["stock_through"] != "2026-12-12" {
			t.Errorf("%s: as_of %v・stock_through %v", target, body["as_of"], body["stock_through"])
		}
	}
}
