package analytics_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"storechat/internal/domain/analytics"

	salesdb "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

func day(value string) *time.Time {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return &parsed
}

func monthStore(month string, storeID int, name string, amount int64) analytics.Row {
	return analytics.Row{Month: month, StoreID: storeID, StoreName: name, SalesAmount: amount}
}

func total(t *testing.T, sales *salesdb.Sales, query analytics.Query) analytics.Result {
	t.Helper()
	result, err := sales.Total(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func expectRows(t *testing.T, got, want []analytics.Row) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("行が違います\n得た: %+v\n期待: %+v", got, want)
	}
}

var monthAndStore = []analytics.Dimension{analytics.Month, analytics.Store}

// データは e2e/fixture.sql。値は手で足し算できる
func TestSales(t *testing.T) {
	sales := salesdb.NewSales(dbtest.WithFixture(t))

	t.Run("T-19 月と店舗ごとに合計する", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: monthAndStore, From: day("2026-09-01"), To: day("2026-11-30")})
		expectRows(t, result.Rows, []analytics.Row{
			monthStore("2026-09", 1, "新宿店", 2600),
			monthStore("2026-09", 2, "渋谷店", 1000),
			monthStore("2026-10", 1, "新宿店", 1400),
			monthStore("2026-10", 2, "渋谷店", 1200),
			monthStore("2026-11", 1, "新宿店", 900),
			monthStore("2026-11", 2, "渋谷店", 1800),
		})
	})

	t.Run("T-20 月だけで合計する", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: []analytics.Dimension{analytics.Month}, From: day("2026-09-01"), To: day("2026-11-30")})
		expectRows(t, result.Rows, []analytics.Row{
			{Month: "2026-09", SalesAmount: 3600},
			{Month: "2026-10", SalesAmount: 2600},
			{Month: "2026-11", SalesAmount: 2700},
		})
	})

	t.Run("T-20 店舗だけで合計する", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: []analytics.Dimension{analytics.Store}, From: day("2026-09-01"), To: day("2026-11-30")})
		expectRows(t, result.Rows, []analytics.Row{
			{StoreID: 1, StoreName: "新宿店", SalesAmount: 4900},
			{StoreID: 2, StoreName: "渋谷店", SalesAmount: 4000},
		})
	})

	t.Run("T-21 期間の最初の日と最後の日は入る", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: []analytics.Dimension{analytics.Month}, From: day("2026-09-30"), To: day("2026-10-15")})
		expectRows(t, result.Rows, []analytics.Row{
			{Month: "2026-09", SalesAmount: 600},
			{Month: "2026-10", SalesAmount: 2600},
		})
	})

	t.Run("T-22 期間を省くと、データの最終日の月までの 3 か月", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: []analytics.Dimension{analytics.Month}})
		if result.From.Format(time.DateOnly) != "2026-09-01" || result.To.Format(time.DateOnly) != "2026-11-30" {
			t.Errorf("期間: %s〜%s", result.From.Format(time.DateOnly), result.To.Format(time.DateOnly))
		}
		expectRows(t, result.Rows, []analytics.Row{
			{Month: "2026-09", SalesAmount: 3600},
			{Month: "2026-10", SalesAmount: 2600},
			{Month: "2026-11", SalesAmount: 2700},
		})
	})

	t.Run("T-23 期間にデータがないと 0 行", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: monthAndStore, From: day("2020-01-01"), To: day("2020-12-31")})
		if result.Rows == nil || len(result.Rows) != 0 {
			t.Errorf("空の一覧のはず: %#v", result.Rows)
		}
	})

	t.Run("T-24 行は切り口の順に並ぶ", func(t *testing.T) {
		result := total(t, sales, analytics.Query{
			GroupBy: []analytics.Dimension{analytics.Store, analytics.Month},
			From:    day("2026-09-01"), To: day("2026-11-30"),
		})
		expectRows(t, result.Rows, []analytics.Row{
			monthStore("2026-09", 1, "新宿店", 2600),
			monthStore("2026-10", 1, "新宿店", 1400),
			monthStore("2026-11", 1, "新宿店", 900),
			monthStore("2026-09", 2, "渋谷店", 1000),
			monthStore("2026-10", 2, "渋谷店", 1200),
			monthStore("2026-11", 2, "渋谷店", 1800),
		})
	})

	t.Run("一覧にない指定は実行しない", func(t *testing.T) {
		cases := map[string]analytics.Query{
			"切り口がない":      {},
			"一覧にない切り口":    {GroupBy: []analytics.Dimension{"age"}},
			"SQL を混ぜた切り口": {GroupBy: []analytics.Dimension{"store_id; DROP TABLE users"}},
			"同じ切り口が 2 回":  {GroupBy: []analytics.Dimension{analytics.Month, analytics.Month}},
			"最初の日だけ":      {GroupBy: monthAndStore, From: day("2026-09-01")},
			"最後の日だけ":      {GroupBy: monthAndStore, To: day("2026-09-30")},
			"順番が逆":        {GroupBy: monthAndStore, From: day("2026-10-01"), To: day("2026-09-01")},
		}
		for name, query := range cases {
			if _, err := sales.Total(context.Background(), query); !errors.Is(err, analytics.ErrInvalidQuery) {
				t.Errorf("%s: ErrInvalidQuery のはず: %v", name, err)
			}
		}
	})
}

// T-22 の境界: データが月の途中で終わるときは、その日まで
func TestDefaultPeriodEndsAtTheLastDayOfData(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2026-12-05', 6, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES ('2026-12-05', 1, 101, 1, 200, 200);`)
	if err != nil {
		t.Fatal(err)
	}
	result := total(t, salesdb.NewSales(pool), analytics.Query{GroupBy: []analytics.Dimension{analytics.Month}})
	if result.From.Format(time.DateOnly) != "2026-10-01" || result.To.Format(time.DateOnly) != "2026-12-05" {
		t.Errorf("期間: %s〜%s", result.From.Format(time.DateOnly), result.To.Format(time.DateOnly))
	}
}

// T-110
func TestPeriodIsCutToTheDaysWithData(t *testing.T) {
	sales := salesdb.NewSales(dbtest.WithFixture(t))
	first, last, err := sales.DataPeriod(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// データより 1 年前から、1 年後まで
	from, to := first.AddDate(-1, 0, 0), last.AddDate(1, 0, 0)
	wantFrom, wantTo := first.Format(time.DateOnly), last.Format(time.DateOnly)

	result := total(t, sales, analytics.Query{GroupBy: []analytics.Dimension{analytics.Month}, From: &from, To: &to})
	expectDates(t, result.From, result.To, wantFrom, wantTo)

	ranking, err := sales.Rank(context.Background(), analytics.RankingQuery{N: 1, From: &from, To: &to})
	if err != nil {
		t.Fatal(err)
	}
	expectDates(t, ranking.From, ranking.To, wantFrom, wantTo)

	// まったく重ならない期間は、指定のまま（0 行になる）
	outside := total(t, sales, analytics.Query{GroupBy: []analytics.Dimension{analytics.Month}, From: day("2020-01-01"), To: day("2020-12-31")})
	expectDates(t, outside.From, outside.To, "2020-01-01", "2020-12-31")
}

// T-158: 結果の行の数の上限（docs/adr/0024-result-row-limit.md）。上限は、テストでは小さくする
func TestSalesRowLimit(t *testing.T) {
	pool := dbtest.WithFixture(t)
	ctx := context.Background()
	// 月と店舗ごとの 3 か月分は 6 行
	sixRows := analytics.Query{GroupBy: monthAndStore, From: day("2026-09-01"), To: day("2026-11-30")}
	limited := func(n int) *salesdb.Sales {
		sales := salesdb.NewSales(pool)
		salesdb.SetMaxRows(sales, n)
		return sales
	}

	t.Run("T-158 本番の上限は 5,000 行", func(t *testing.T) {
		if analytics.MaxRows != 5000 {
			t.Errorf("上限: %d", analytics.MaxRows)
		}
	})

	t.Run("T-158 上限を超えると、集計せずに断る", func(t *testing.T) {
		result, err := limited(5).Total(ctx, sixRows)
		if !errors.Is(err, analytics.ErrTooManyRows) {
			t.Fatalf("ErrTooManyRows のはずです: %v", err)
		}
		if len(result.Rows) != 0 {
			t.Errorf("行を返しています: %d 行", len(result.Rows))
		}
	})

	t.Run("T-158 ちょうど上限までは返す", func(t *testing.T) {
		result, err := limited(6).Total(ctx, sixRows)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Rows) != 6 {
			t.Errorf("6 行のはずです: %d 行", len(result.Rows))
		}
	})

	t.Run("T-158 前の期間の側が超えても断る", func(t *testing.T) {
		// 10 月の店舗と商品ごとは 2 行、比べる 9 月は 3 行
		compared := analytics.Query{GroupBy: []analytics.Dimension{analytics.Store, analytics.Product},
			Compare: analytics.PreviousMonth, From: day("2026-10-01"), To: day("2026-10-31")}
		if _, err := limited(2).Total(ctx, compared); !errors.Is(err, analytics.ErrTooManyRows) {
			t.Errorf("9 月の側が 3 行で、上限の 2 行を超えるので、断るはずです: %v", err)
		}
		if _, err := limited(3).Total(ctx, compared); err != nil {
			t.Errorf("上限が 3 行なら、答えるはずです: %v", err)
		}
	})
}
