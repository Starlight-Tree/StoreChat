package postgres_test

import (
	"context"
	"math"
	"testing"
	"time"

	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// T-498: 発注点の一覧の各行と、在庫の推移に、欠品のリスク（0〜1）・段階・おそれが出る日（なしはゼロの日付）が入り、
// 一覧の全体に、段階ごとの件数が入る。一覧に入る組と並びは、今のまま（docs/adr/0067-stockout-risk.md）。
// withReorder の 4 組: 池袋店の牛乳は、在庫 1・12-01 の予測 4・95% 点 6 で、1 − Φ(−3.5 ÷ (2 ÷ 1.645)) ＝ 99.8%（高・12-01 から）。
// 新宿店の緑茶は、在庫 10・予測 1・95% 点 7 の 2 日で、2 日目の 1 − Φ(7.5 ÷ (6 ÷ 1.645 × √2)) ＝ 7.3%（低・12-02 から）。
// 渋谷店と新宿店の牛乳は、予測の合計が使える数より多い（切れる見込み）ので、50% を超える（高）
func TestReorderPointsCarryTheStockoutRisk(t *testing.T) {
	pool := withReorder(t)
	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 4 || report.HighRisk != 3 || report.MediumRisk != 0 || report.LowRisk != 1 {
		t.Fatalf("全部 %d・高 %d・中 %d・低 %d、期待 4・3・0・1", report.Total, report.HighRisk, report.MediumRisk, report.LowRisk)
	}
	want := map[[2]int]struct {
		risk float64
		tier analytics.RiskLevel
		from string
	}{
		{3, 101}: {0.9980037, analytics.RiskHigh, "2026-12-01"},
		{1, 102}: {0.0729748, analytics.RiskLow, "2026-12-02"},
		{2, 101}: {-1, analytics.RiskHigh, ""},
		{1, 101}: {-1, analytics.RiskHigh, ""},
	}
	for _, row := range report.Rows {
		w := want[[2]int{row.StoreID, row.ProductID}]
		if row.RiskTier != w.tier || (w.risk >= 0 && math.Abs(row.StockoutRisk-w.risk) > 1e-6) ||
			(w.from != "" && row.RiskFrom.Format(time.DateOnly) != w.from) {
			t.Errorf("%s %s: リスク %.7f・段階 %q・日 %v、期待 %.7f・%q・%s", row.StoreName, row.ProductName, row.StockoutRisk, row.RiskTier,
				row.RiskFrom.Format(time.DateOnly), w.risk, w.tier, w.from)
		}
	}

	trend, err := postgres.NewSales(pool).StockTrend(context.Background(), 3, 101)
	if err != nil {
		t.Fatal(err)
	}
	if trend.RiskTier != analytics.RiskHigh || math.Abs(trend.StockoutRisk-0.9980037) > 1e-6 || trend.RiskFrom.Format(time.DateOnly) != "2026-12-01" {
		t.Errorf("在庫の推移: リスク %.7f・段階 %q・日 %v、期待 0.9980037・high・2026-12-01", trend.StockoutRisk, trend.RiskTier, trend.RiskFrom)
	}
}

// T-513: 今の在庫が 0 の組は、発注点の一覧の行でも在庫の推移でも、段階が out（欠品中）・確率が 1・おそれが出る日なし（docs/adr/0069-stockout-terms.md）。
// withReorder の池袋店の牛乳（在庫 1 で高 99.8%。T-498）を在庫 0 にすると、欠品中 1・高 2・低 1 になる（高に重ねて数えない）
func TestOutOfStockHasNoRiskTier(t *testing.T) {
	pool := withReorder(t)
	exec(t, pool, `UPDATE inventory_daily SET stock_end = 0 WHERE day_date = '2026-11-30' AND store_id = 3 AND product_id = 101`)
	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 4 || report.OutOfStock != 1 || report.HighRisk != 2 || report.MediumRisk != 0 || report.LowRisk != 1 {
		t.Fatalf("全部 %d・欠品中 %d・高 %d・中 %d・低 %d、期待 4・1・2・0・1", report.Total, report.OutOfStock, report.HighRisk, report.MediumRisk, report.LowRisk)
	}
	found := false
	for _, row := range report.Rows {
		if row.StoreID != 3 || row.ProductID != 101 {
			continue
		}
		found = true
		if row.RiskTier != analytics.RiskOut || row.StockoutRisk != 1 || !row.RiskFrom.IsZero() {
			t.Errorf("一覧の行: リスク %v・段階 %q・日 %v、期待 1・out・なし", row.StockoutRisk, row.RiskTier, row.RiskFrom)
		}
	}
	if !found {
		t.Fatal("池袋店の牛乳が一覧にありません")
	}

	trend, err := postgres.NewSales(pool).StockTrend(context.Background(), 3, 101)
	if err != nil {
		t.Fatal(err)
	}
	if trend.RiskTier != analytics.RiskOut || trend.StockoutRisk != 1 || !trend.RiskFrom.IsZero() {
		t.Errorf("在庫の推移: リスク %v・段階 %q・日 %v、期待 1・out・なし", trend.StockoutRisk, trend.RiskTier, trend.RiskFrom)
	}
}
