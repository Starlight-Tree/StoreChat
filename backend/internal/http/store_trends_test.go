package http_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// T-768: 店長の要求は、店舗ごとの在庫の推移の入口でも、担当の店舗の制限が部品の呼び出しまで届く。商品の番号は、そのまま部品に渡る。
// 返事は、stores に、1 組の在庫の推移（/inventory/stock-trend）と同じ形で、部品の並びのまま並べる（docs/adr/0092-stock-trend-stores.md）
func TestStoreTrendsEntrancePassesTheCallerAndReturnsTheStores(t *testing.T) {
	f := newFake()
	f.store = &access.Store{ID: 3, Name: "池袋店"}
	ikebukuro := analytics.StockTrend{AsOf: day("2026-11-30"), StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, LostSales: 600,
		NextDelivery: day("2026-12-02"), NextOrderableDelivery: day("2026-12-02"), RiskTier: analytics.RiskHigh,
		History: []analytics.StockDay{{Day: day("2026-11-30"), Stock: 1, Received: 2, Sold: 3}}}
	shinjuku := ikebukuro
	shinjuku.StoreID, shinjuku.StoreName, shinjuku.LostSales = 1, "新宿店", 200
	f.storeTrends = []analytics.StockTrend{ikebukuro, shinjuku}

	got := send(f.server(), http.MethodGet, "/inventory/store-trends?product_id=101", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if store := f.stores["store-trends"]; store == nil || *store != 3 {
		t.Errorf("担当の店舗の制限が届いていません: %v", store)
	}
	if f.storeTrendsProduct != 101 {
		t.Errorf("商品の番号が届いていません: %d", f.storeTrendsProduct)
	}

	var body struct{ Stores []json.RawMessage }
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Stores) != 2 {
		t.Fatalf("店舗の数 = %d: %s", len(body.Stores), got.Body)
	}
	for i, trend := range f.storeTrends {
		f.trend = trend
		one := send(f.server(), http.MethodGet, "/inventory/stock-trend?store_id=3&product_id=101", "")
		if want := strings.TrimSpace(one.Body.String()); string(body.Stores[i]) != want {
			t.Errorf("%d 件目が、1 組の推移と違います。得た: %s\n期待: %s", i+1, body.Stores[i], want)
		}
	}
}

// T-768: 番号がない・形が誤る（400）ときは、部品を呼ばない。出せない（404）は、決まった本文
func TestStoreTrendsEntranceAnswersWithTheSpecifiedErrors(t *testing.T) {
	const invalid = `{"code":"invalid_request","message":"送った内容に誤りがあります。"}`
	cases := []struct {
		name, target, body string
		err                error
		status             int
		called             bool
	}{
		{"商品の番号がない", "/inventory/store-trends", invalid, nil, http.StatusBadRequest, false},
		{"形の誤った商品", "/inventory/store-trends?product_id=abc", invalid, nil, http.StatusBadRequest, false},
		{"商品の在庫がない", "/inventory/store-trends?product_id=999", `{"code":"not_found","message":"その商品の在庫はありません。"}`, analytics.ErrNoItem, http.StatusNotFound, true},
		{"在庫か予測がない", "/inventory/store-trends?product_id=101", `{"code":"not_found","message":"在庫の推移を出せません。在庫と予測が、まだそろっていません。"}`, analytics.ErrNoOutlook, http.StatusNotFound, true},
	}
	for _, c := range cases {
		f := newFake()
		f.storeTrendsErr = c.err
		got := send(f.server(), http.MethodGet, c.target, "")
		if _, called := f.stores["store-trends"]; got.Code != c.status || strings.TrimSpace(got.Body.String()) != c.body || called != c.called {
			t.Errorf("%s: 得た %d %s（呼ばれた: %v）", c.name, got.Code, got.Body, called)
		}
	}
}
