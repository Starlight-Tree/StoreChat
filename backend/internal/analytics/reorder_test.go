package analytics_test

import (
	"slices"
	"testing"

	"storechat/internal/analytics"
)

// T-411: 発注点の行は、失う売上の見込みの多い順。同じなら不足の目安の多い順、それも同じなら店舗・商品の番号の順（docs/adr/0053-reorder-point.md）
func TestCompareReorder(t *testing.T) {
	rows := []analytics.ReorderRow{
		{StoreID: 1, ProductID: 1, LostSales: 0, Shortfall: 9},
		{StoreID: 1, ProductID: 2, LostSales: 600, Shortfall: 1},
		{StoreID: 2, ProductID: 1, LostSales: 200, Shortfall: 3},
		{StoreID: 1, ProductID: 3, LostSales: 200, Shortfall: 5},
		{StoreID: 1, ProductID: 4, LostSales: 0, Shortfall: 9},
	}
	slices.SortFunc(rows, analytics.CompareReorder)
	var got [][2]int
	for _, row := range rows {
		got = append(got, [2]int{row.StoreID, row.ProductID})
	}
	if want := [][2]int{{1, 2}, {1, 3}, {2, 1}, {1, 1}, {1, 4}}; !slices.Equal(got, want) {
		t.Errorf("並び（店舗, 商品）= %v、期待 %v", got, want)
	}
}

// T-410 T-411 T-412: 発注点は、次の入庫の前の日までの、日ごとの 95% 点の合計（docs/adr/0064-reorder-quantile.md）。
// 在庫が発注点以下なら下回りで、不足の目安は、発注点 − 今の在庫（切り上げ）。予測の合計（売れる見込み）が在庫より多いときは、欠品の見込みの印が付く（docs/adr/0053-reorder-point.md）
func TestReorder(t *testing.T) {
	cases := []struct {
		name  string
		stock int
		daily []float64
		upper []float64
		want  analytics.Reordering
	}{
		{"発注点は 95% 点の合計（3 + 3）。売れる見込み 4 が在庫 3 より多いので、欠品の見込みの印も付く", 3, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 6, Shortfall: 3, Below: true, StockoutExpected: true}},
		{"在庫は売れる見込みより多いが、発注点には足りない。欠品の見込みの印は付かない", 5, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 6, Shortfall: 1, Below: true, StockoutExpected: false}},
		{"在庫が発注点ちょうどなら、下回りに入る（以下）。不足の目安は 0", 6, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 6, Shortfall: 0, Below: true, StockoutExpected: false}},
		{"在庫が発注点より多ければ、下回りではない。不足の目安は 0", 50, nil, nil,
			analytics.Reordering{ReorderPoint: 0, Shortfall: 0, Below: false, StockoutExpected: false}},
		{"丸める前の値で比べる。発注点が 4.04 で在庫が 4 なら、下回りで、不足の目安は 1（切り上げ）", 4, []float64{4.04}, []float64{4.04},
			analytics.Reordering{ReorderPoint: 4, Shortfall: 1, Below: true, StockoutExpected: true}},
	}
	for _, c := range cases {
		if got := analytics.Reorder(c.stock, c.daily, c.upper); got != c.want {
			t.Errorf("%s:\n得た %+v\n期待 %+v", c.name, got, c.want)
		}
	}
}
