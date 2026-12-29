package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// addNextDay は、最後の日（11-30）の翌日の、在庫・売上・発注を足す。予測は 11-30 までのまま（夜のバッチは終わり、予測はまだできていない。
// docs/adr/0089-forecast-after-batch.md）。12-01 に出した発注は、数えると、渋谷店の牛乳と新宿店の冬至かぼちゃが足りてしまう数にしてある
func addNextDay(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	exec(t, pool, `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2026-12-01', 2, false, false);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-12-01', 1, 101, 90, 90, false), ('2026-12-01', 1, 102, 0, 0, true), ('2026-12-01', 2, 101, 70, 70, false), ('2026-12-01', 3, 101, 0, 0, true);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES ('2026-12-01', 3, 101, 50, 200, 10000);
		INSERT INTO purchase_orders (day_date, store_id, product_id, arrives_on, units) VALUES
		  ('2026-12-01', 2, 101, '2026-12-03', 60), ('2026-12-01', 1, 204, '2026-12-21', 60);`)
}

// T-739: 在庫が予測より新しいときは、予測を作った日の時点で出す。数は、その日に出したものと同じで、在庫の最後の日だけが進む
func TestStockAnswersStayOnTheDayOfTheForecast(t *testing.T) {
	ctx := context.Background()
	pool := withEvents(t)
	sales := postgres.NewSales(pool)
	type answers struct {
		outlook analytics.OutlookReport
		reorder analytics.ReorderReport
		risks   analytics.StockoutRiskReport
		events  analytics.EventReport
		trend   analytics.StockTrend
	}
	read := func() (found answers) {
		t.Helper()
		var errs [5]error
		found.outlook, errs[0] = sales.Outlook(ctx, nil)
		found.reorder, errs[1] = sales.ReorderPoints(ctx, nil)
		found.risks, errs[2] = sales.StockoutRisks(ctx, nil)
		found.events, errs[3] = sales.EventDeadlines(ctx, nil)
		found.trend, errs[4] = sales.StockTrend(ctx, 2, 101)
		if err := errors.Join(errs[:]...); err != nil {
			t.Fatal(err)
		}
		return found
	}
	through := func(found answers) [4]string {
		return [4]string{found.outlook.StockThrough.Format(time.DateOnly), found.reorder.StockThrough.Format(time.DateOnly),
			found.events.StockThrough.Format(time.DateOnly), found.trend.StockThrough.Format(time.DateOnly)}
	}

	before := read()
	if got := through(before); got != [4]string{"2026-11-30", "2026-11-30", "2026-11-30", "2026-11-30"} {
		t.Errorf("日がそろっているときの、在庫の最後の日: %v", got)
	}
	addNextDay(t, pool)
	after := read()
	if got := through(after); got != [4]string{"2026-12-01", "2026-12-01", "2026-12-01", "2026-12-01"} {
		t.Errorf("在庫が 1 日新しいときの、在庫の最後の日: %v", got)
	}
	if !after.reorder.AsOf.Equal(date("2026-11-30")) || after.reorder.Total == 0 || len(after.events.Rows) == 0 {
		t.Fatalf("在庫の日 %v・発注点以下 %d 件・行事 %d 件", after.reorder.AsOf, after.reorder.Total, len(after.events.Rows))
	}
	day := date("2026-11-30")
	after.outlook.StockThrough, after.reorder.StockThrough, after.events.StockThrough, after.trend.StockThrough = day, day, day, day
	for name, pair := range map[string][2]any{
		"欠品の見込み": {after.outlook, before.outlook}, "発注点": {after.reorder, before.reorder}, "欠品リスク": {after.risks, before.risks},
		"行事の期限": {after.events, before.events}, "在庫の推移": {after.trend, before.trend},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s が、予測を作った日に出した数と違う:\n得た %+v\n期待 %+v", name, pair[0], pair[1])
		}
	}
}

// T-740: 予測を作った日の在庫がないときは、出せない（予測が在庫より新しいとき）
func TestStockAnswersNeedTheStockOfTheForecastDay(t *testing.T) {
	pool := withEvents(t)
	exec(t, pool, `UPDATE forecast_runs SET trained_until = '2026-12-01'`)
	sales := postgres.NewSales(pool)
	if _, err := sales.ReorderPoints(context.Background(), nil); !errors.Is(err, analytics.ErrNoOutlook) {
		t.Errorf("発注点: %v", err)
	}
	if _, err := sales.EventDeadlines(context.Background(), nil); !errors.Is(err, analytics.ErrNoOutlook) {
		t.Errorf("行事の期限: %v", err)
	}
}
