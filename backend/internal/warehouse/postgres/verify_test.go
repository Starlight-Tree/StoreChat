package postgres_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// withStoreMonthsReturned は、売上・客数のデータ（店舗 1・2・3。T-256 と同じ値）のある DB に、9 月の直接集計の結果を、集計テーブルへ戻したものを作る
func withStoreMonthsReturned(t *testing.T) (*pgxpool.Pool, warehouse.Month) {
	t.Helper()
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (3, '新橋店', 1, 'suburb');
		INSERT INTO store_daily (day_date, store_id, customers) VALUES
		  ('2026-09-01', 1, 7), ('2026-09-30', 1, 2), ('2026-09-01', 2, 3)`)
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	var csv bytes.Buffer
	aggregate := warehouse.Aggregate{Name: "agg_store_month"}
	if _, err := postgres.NewDirect(pool).Aggregate(context.Background(), aggregate, month, &csv); err != nil {
		t.Fatal(err)
	}
	if _, err := postgres.NewAggregates(pool).ReplaceAggregate(context.Background(), aggregate, month, &csv); err != nil {
		t.Fatal(err)
	}
	return pool, month
}

// T-264: DB の集計テーブルが、直接集計と同じなら、違いは 0。値が違う・行が足りないときは、違う行の数を返す。ほかの月の行は比べない
func TestVerifyCountsTheRowsThatDifferFromTheDirectAggregate(t *testing.T) {
	cases := []struct {
		name   string
		change string // 集計テーブルを、わざとずらす SQL
		want   int64
	}{
		{"同じ", "", 0},
		{"値が違う", "UPDATE agg_store_month SET sales_amount = sales_amount + 1 WHERE store_id = 1", 1},
		{"行が足りない", "DELETE FROM agg_store_month WHERE store_id = 2", 1},
		{"値が違う 2 行と、足りない 1 行", "UPDATE agg_store_month SET customers = customers + 1 WHERE store_id IN (1, 2); DELETE FROM agg_store_month WHERE store_id = 3", 3},
		{"戻していない（集計テーブルが空）", "DELETE FROM agg_store_month", 3},
		// 8 月の行は、9 月の突き合わせに入らない（店舗 1 の 8 月は、直接集計と違う値）
		{"ほかの月の行がある", "INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received, stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount) VALUES ('2026-08-01', 1, 9, 9, 9, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool, month := withStoreMonthsReturned(t)
			if c.change != "" {
				if _, err := pool.Exec(context.Background(), c.change); err != nil {
					t.Fatal(err)
				}
			}

			got, err := postgres.NewVerifier(pool).Verify(context.Background(), warehouse.Aggregate{Name: "agg_store_month"}, month)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("違う行の数: %d（期待は %d）", got, c.want)
			}
		})
	}
}

// T-264: 知らない集計は、断る
func TestVerifyRefusesAnUnknownAggregate(t *testing.T) {
	pool, month := withStoreMonthsReturned(t)

	_, err := postgres.NewVerifier(pool).Verify(context.Background(), warehouse.Aggregate{Name: "users"}, month)

	if err == nil || !strings.Contains(err.Error(), "users") {
		t.Errorf("エラー: %v（期待は、名前を付けた断り）", err)
	}
}
