package analytics_test

import (
	"slices"
	"testing"

	"storechat/internal/analytics"
)

// T-411: 発注点の行は、機会ロスの見込みの大きい順。同じなら不足の目安の多い順、それも同じなら店舗・商品の番号の順（docs/adr/0053-reorder-point.md）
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

// T-410 T-411 T-412 T-491: 発注点は、次に発注できる入庫の前の日までの二乗和（予測の合計 ＋ √〔日ごとの余裕の二乗の合計〕。docs/adr/0066-order-lead-time.md）。
// 今の在庫 ＋ 発注済みの数（届く数の合計）が発注点以下なら下回りで、不足の目安は、発注点 − 今の在庫 − 発注済みの数（切り上げ）。
// 欠品の見込みは、届く数を入荷の日に足しながら予測を引いて、足りない日があるとき（docs/adr/0053-reorder-point.md）
func TestReorder(t *testing.T) {
	cases := []struct {
		name     string
		stock    int
		arrivals []int
		daily    []float64
		upper    []float64
		want     analytics.Reordering
	}{
		{"発注点は 4 ＋ √(1² ＋ 1²) ＝ 5.41。売れる見込み 4 が在庫 3 より多いので、欠品の見込みの印も付く", 3, nil, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 5.4, Shortfall: 3, Below: true, StockoutExpected: true}},
		{"在庫は売れる見込みより多いが、発注点には足りない。欠品の見込みの印は付かない", 5, nil, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 5.4, Shortfall: 1, Below: true, StockoutExpected: false}},
		{"発注済みの数を足すと、発注点より多い。下回りではなく、欠品の見込みもない（2 日目に 3 個届く）", 3, []int{0, 3}, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 5.4, Shortfall: 0, Below: false, StockoutExpected: false}},
		{"発注済みの数を足しても、発注点以下。不足の目安は 5.41 − 1 − 3 の切り上げ。届く前の 1 日目に切れる", 1, []int{0, 3}, []float64{2, 2}, []float64{3, 3},
			analytics.Reordering{ReorderPoint: 5.4, Shortfall: 2, Below: true, StockoutExpected: true}},
		{"95% 点が予測より小さい日は、余裕を 0 とする。発注点 4.04 で在庫 4 なら、下回りで、不足の目安は 1（切り上げ）", 4, nil, []float64{4.04}, []float64{3},
			analytics.Reordering{ReorderPoint: 4, Shortfall: 1, Below: true, StockoutExpected: true}},
		{"予測がなければ発注点は 0。在庫が多ければ、下回りではない", 50, nil, nil, nil,
			analytics.Reordering{ReorderPoint: 0, Shortfall: 0, Below: false, StockoutExpected: false}},
	}
	for _, c := range cases {
		if got := analytics.Reorder(c.stock, c.arrivals, c.daily, c.upper); got != c.want {
			t.Errorf("%s:\n得た %+v\n期待 %+v", c.name, got, c.want)
		}
	}
}
