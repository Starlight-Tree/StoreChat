package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// withEvents は、withReorder（最後の日は 11-30 の月曜。入庫は、新宿店が月・木、渋谷店が火・金、池袋店が水・土）に、行事の商品を足した DB を作る。
//
//	冬至（12-22 火）の冬至かぼちゃ: 予測は、12-22 が 20 個・ほかの日は 0。95% 点は 24 個。入荷まで 7 日
//	クリスマス（12-24 木）のケーキ: 予測は、12-24 が 10 個・ほかの日は 0。95% 点は 14 個。新宿店だけ予測がある。入荷まで 7 日
//	大みそか（12-31）のそば: 予測の 28 日（12-28 まで）の外
//	渋谷店のかぼちゃは、12-22 に 30 個届く発注が済んでいる → 足りる
func withEvents(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := withReorder(t)
	exec(t, pool, `
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES
		  (204, '冬至かぼちゃ', 1, 250), (205, 'クリスマスケーキ', 1, 2980), (206, '年越しそば', 1, 380);
		INSERT INTO lead_times (product_id, lead_days) VALUES (204, 7), (205, 7), (206, 7);
		INSERT INTO event_dates (event_id, event_date, event_name) VALUES
		  (4, '2025-12-22', '冬至'), (4, '2026-12-22', '冬至'), (5, '2026-12-24', 'クリスマス'), (6, '2026-12-31', '大みそか');
		INSERT INTO event_products (product_id, event_id, sells_before, sells_after) VALUES (204, 4, 14, 1), (205, 5, 14, 1), (206, 6, 14, 1);
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), s, 204, day::date, CASE WHEN day = '2026-12-22' THEN 20 ELSE 0 END, CASE WHEN day = '2026-12-22' THEN 24 ELSE 0 END
		FROM generate_series(1, 3) s, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day
		UNION ALL
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 205, day::date, CASE WHEN day = '2026-12-24' THEN 10 ELSE 0 END, CASE WHEN day = '2026-12-24' THEN 14 ELSE 0 END
		FROM generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;
		INSERT INTO purchase_orders (day_date, store_id, product_id, arrives_on, units) VALUES ('2026-11-29', 2, 204, '2026-12-22', 30);`)
	return pool
}

// T-642: 行事の日が予測の 28 日に入った行事の、足りない組だけを、発注の期限の早い順に返す（docs/adr/0079-event-order-deadline.md）。
// 去年の行事・28 日より先の行事・発注済みで足りる組・予測のない組は出ない。在庫の行がない組は、在庫 0 とみなす
func TestEventDeadlinesListWhatIsShortByTheDeadline(t *testing.T) {
	report, err := postgres.NewSales(withEvents(t)).EventDeadlines(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pumpkin := analytics.EventRow{EventName: "冬至", EventDate: date("2026-12-22"), ProductID: 204, ProductName: "冬至かぼちゃ", Needed: 24, Shortfall: 24}
	want := []analytics.EventRow{pumpkin, pumpkin, {
		EventName: "クリスマス", EventDate: date("2026-12-24"), StoreID: 1, StoreName: "新宿店", ProductID: 205, ProductName: "クリスマスケーキ",
		Delivery: date("2026-12-24"), OrderBy: date("2026-12-17"), DaysLeft: 17, Needed: 14, Shortfall: 14,
	}}
	// 新宿店（月・木）は 12-21 の入庫、池袋店（水・土）は 12-19 の入庫
	want[0].StoreID, want[0].StoreName, want[0].Delivery, want[0].OrderBy, want[0].DaysLeft = 3, "池袋店", date("2026-12-19"), date("2026-12-12"), 12
	want[1].StoreID, want[1].StoreName, want[1].Delivery, want[1].OrderBy, want[1].DaysLeft = 1, "新宿店", date("2026-12-21"), date("2026-12-14"), 14
	if !report.AsOf.Equal(date("2026-11-30")) || !reflect.DeepEqual(report.Rows, want) {
		t.Errorf("在庫の日 %v、行:\n%+v\n期待:\n%+v", report.AsOf, report.Rows, want)
	}
}

// T-642: 期限を過ぎても足りない組は、過ぎた印を付けて、行事の日まで残す。最後の日の終わりには、その日の発注も済んでいるので、期限が最後の日なら過ぎている
func TestEventDeadlinesKeepWhatIsOverdue(t *testing.T) {
	pool := withEvents(t)
	exec(t, pool, `UPDATE event_dates SET event_date = '2026-12-07' WHERE event_id = 5; -- 月曜。新宿店の入庫は 12-07、期限は 11-30
		UPDATE event_dates SET event_date = '2026-11-30' WHERE event_id = 4 AND event_date = '2026-12-22'; -- 今日の行事は、もう終わり
		UPDATE forecasts SET predicted_units = 10, upper_units = 14 WHERE product_id = 205 AND target_date = '2026-12-07'`)
	report, err := postgres.NewSales(pool).EventDeadlines(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Rows) != 1 || !report.Rows[0].Overdue || report.Rows[0].DaysLeft != 0 || report.Rows[0].Shortfall != 14 {
		t.Errorf("期限を過ぎた行事: %+v", report.Rows)
	}
}

// T-643: 店長には担当の店舗だけが返り、ほかの店舗を指定すると断る。在庫か予測がそろわないときは、発注点と同じく出せない
func TestEventDeadlinesAreScopedToTheManagersStore(t *testing.T) {
	sales := postgres.NewSales(withEvents(t))
	three := 3
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	report, err := sales.EventDeadlines(shinjuku, nil)
	if err != nil || len(report.Rows) != 2 || report.Rows[0].StoreID != 1 || report.Rows[1].StoreID != 1 {
		t.Errorf("店長: %+v %v", report.Rows, err)
	}
	if _, err := sales.EventDeadlines(shinjuku, &three); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長が、ほかの店舗を指定したとき: %v", err)
	}
	if report, err := sales.EventDeadlines(context.Background(), &three); err != nil || len(report.Rows) != 1 || report.Rows[0].StoreID != 3 {
		t.Errorf("本部（池袋店を指定）: %+v %v", report.Rows, err)
	}
	old := withEvents(t)
	exec(t, old, `UPDATE forecast_runs SET trained_until = '2026-11-29'`)
	if _, err := postgres.NewSales(old).EventDeadlines(context.Background(), nil); !errors.Is(err, analytics.ErrNoOutlook) {
		t.Errorf("予測の日が在庫の日と違うとき: %v", err)
	}
}
