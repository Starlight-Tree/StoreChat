package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"

	"storechat/internal/analytics/postgres"
	"storechat/internal/dbtest"
)

// T-549（ADR-0071）。データは e2e/fixture.sql（牛乳 1L = 101、緑茶 500ml = 102）
func TestSalesOfChosenProducts(t *testing.T) {
	sales := postgres.NewSales(dbtest.WithFixture(t))
	ctx := context.Background()
	byMonth := []analytics.Dimension{analytics.Month}

	t.Run("選んだ商品だけを合計し、絞った商品を結果に入れる", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: byMonth, ProductIDs: []int{101}})
		expectRows(t, result.Rows, []analytics.Row{
			{Month: "2026-09", SalesAmount: 3000}, {Month: "2026-10", SalesAmount: 1400}, {Month: "2026-11", SalesAmount: 2400}})
		want := &analytics.ProductFilter{Products: []analytics.Entity{{Kind: analytics.ProductEntity, ID: 101, Name: "牛乳 1L"}}}
		if !reflect.DeepEqual(result.Filter, want) {
			t.Fatalf("絞った商品: %+v", result.Filter)
		}
		if label := result.Filter.Label(); label != "牛乳 1L" {
			t.Errorf("呼び名: %q", label)
		}
	})

	t.Run("いくつもの商品を合計する", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: byMonth, ProductIDs: []int{102, 101}})
		expectRows(t, result.Rows, []analytics.Row{
			{Month: "2026-09", SalesAmount: 3600}, {Month: "2026-10", SalesAmount: 2600}, {Month: "2026-11", SalesAmount: 2700}})
		if label := result.Filter.Label(); label != "2 商品" {
			t.Errorf("呼び名: %q", label)
		}
		result.Filter.Word = "茶"
		if label := result.Filter.Label(); label != "「茶」を含む 2 商品" {
			t.Errorf("言葉で探したときの呼び名: %q", label)
		}
	})

	t.Run("比べる月も、同じ商品で絞る", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: byStore, ProductIDs: []int{101}, Compare: analytics.PreviousMonth})
		if len(result.Rows) != 2 {
			t.Fatalf("行の数: %d", len(result.Rows))
		}
		expectCompared(t, result.Rows[0], 600, 1400, 600.0/1400)
		// 渋谷店の 10 月は、緑茶だけが売れている
		if row := result.Rows[1]; row.SalesAmount != 1800 || row.CompareAmount != nil {
			t.Errorf("渋谷店: %+v", row)
		}
	})

	t.Run("絞らなければ、絞った商品は入らない", func(t *testing.T) {
		if result := total(t, sales, analytics.Query{GroupBy: byMonth}); result.Filter != nil {
			t.Errorf("%+v", result.Filter)
		}
	})

	t.Run("店長は、担当の店舗だけ", func(t *testing.T) {
		manager := access.Limit(ctx, access.Store{ID: 1, Name: "新宿店"})
		result, err := sales.Total(manager, analytics.Query{GroupBy: byMonth, ProductIDs: []int{101}})
		if err != nil {
			t.Fatal(err)
		}
		expectRows(t, result.Rows, []analytics.Row{
			{Month: "2026-09", SalesAmount: 2000}, {Month: "2026-10", SalesAmount: 1400}, {Month: "2026-11", SalesAmount: 600}})
	})

	t.Run("時間帯との組み合わせと、ない商品の番号は断る", func(t *testing.T) {
		for name, query := range map[string]analytics.Query{
			"時間帯":       {GroupBy: []analytics.Dimension{analytics.Hour}, ProductIDs: []int{101}},
			"ない商品":      {GroupBy: byMonth, ProductIDs: []int{101, 999}},
			"負の番号":      {GroupBy: byMonth, ProductIDs: []int{-1}},
			"同じ商品が 2 回": {GroupBy: byMonth, ProductIDs: []int{101, 101}},
		} {
			if _, err := sales.Total(ctx, query); !errors.Is(err, analytics.ErrInvalidQuery) {
				t.Errorf("%s: ErrInvalidQuery のはず: %v", name, err)
			}
		}
	})
}

// T-549: 名前の照合に使う、全部の商品とカテゴリ
func TestProductsListsEveryProductWithItsCategory(t *testing.T) {
	products, err := postgres.NewSales(dbtest.WithFixture(t)).Products(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []analytics.CatalogProduct{{ID: 101, Name: "牛乳 1L", CategoryID: 1}, {ID: 102, Name: "緑茶 500ml", CategoryID: 1}}
	if !reflect.DeepEqual(products, want) {
		t.Errorf("%+v", products)
	}
}
