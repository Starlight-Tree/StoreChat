package postgres_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
)

// 集計テーブルと、その列。並びは docs/design.md の DB スキーマと同じ。
// values は、1 行を入れるときの、年月より後ろの列の値。ABC のランクがある表は、最後が $2
var aggregateTables = []struct {
	name    string
	columns []string
	values  string
	ranked  bool
}{
	{
		name: "agg_store_month",
		columns: []string{"year_month", "store_id", "sales_amount", "units", "customers",
			"month_end_stock", "received", "stockout_item_days", "item_days", "stock_day_sum", "stock_days",
			"visits", "visiting_members", "repeat_members", "member_amount"},
		values: "1, 2600, 14, 9, 40, 26, 1, 3, 70, 2, 3, 2, 1, 2400",
	},
	{
		name: "agg_product_month",
		columns: []string{"year_month", "product_id", "sales_amount", "units",
			"stockout_days", "item_days", "sales_rank", "cumulative_sales", "abc_class"},
		values: "101, 3000, 15, 0, 2, 1, 3000, $2",
		ranked: true,
	},
	{
		name: "agg_store_product_month",
		columns: []string{"year_month", "store_id", "product_id", "sales_amount", "units",
			"stockout_days", "item_days", "sales_rank", "cumulative_sales", "abc_class"},
		values: "1, 101, 2000, 10, 0, 1, 1, 2000, $2",
		ranked: true,
	},
	{
		name:    "agg_store_hour_month",
		columns: []string{"year_month", "store_id", "hour", "sales_amount"},
		values:  "1, 12, 600",
	},
}

// insertAggregate は、集計テーブルに 1 行を入れてみて、結果を返す。入れた行は残さない
func insertAggregate(t *testing.T, pool *pgxpool.Pool, index int, yearMonth, class string) error {
	t.Helper()
	table := aggregateTables[index]
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()

	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES ($1, %s)", table.name, strings.Join(table.columns, ", "), table.values)
	args := []any{yearMonth}
	if table.ranked {
		args = append(args, class)
	}
	_, err = tx.Exec(t.Context(), sql, args...)
	return err
}

// isCheckViolation は、CHECK の違反（SQLSTATE 23514）で断られたかを答える
func isCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}

// T-255: 集計テーブル 4 つがあり、列は設計書の並びのとおり
func TestAggregateTablesExistWithTheDesignedColumns(t *testing.T) {
	pool := dbtest.New(t)
	for _, table := range aggregateTables {
		t.Run(table.name, func(t *testing.T) {
			rows, err := pool.Query(t.Context(), `
				SELECT column_name::text FROM information_schema.columns
				WHERE table_schema = current_schema() AND table_name = $1
				ORDER BY ordinal_position`, table.name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, table.columns) {
				t.Errorf("列: %v\n期待: %v", got, table.columns)
			}
		})
	}
}

// T-255: 月は、月の最初の日だけを受け付ける。データは e2e/fixture.sql（店舗 1・商品 101 がある）
func TestAggregateTablesAcceptOnlyTheFirstDayOfAMonth(t *testing.T) {
	pool := dbtest.WithFixture(t)
	for index, table := range aggregateTables {
		t.Run(table.name, func(t *testing.T) {
			if err := insertAggregate(t, pool, index, "2026-09-01", "A"); err != nil {
				t.Errorf("月の最初の日（2026-09-01）を入れられません: %v", err)
			}
			for _, day := range []string{"2026-09-02", "2026-09-30"} {
				if err := insertAggregate(t, pool, index, day, "A"); !isCheckViolation(err) {
					t.Errorf("%s を入れた結果: %v（期待は CHECK の違反）", day, err)
				}
			}
		})
	}
}

// T-255: ABC のランクは、A・B・C だけを受け付ける。データは e2e/fixture.sql（店舗 1・商品 101 がある）
func TestRankedAggregateTablesAcceptOnlyABC(t *testing.T) {
	pool := dbtest.WithFixture(t)
	for index, table := range aggregateTables {
		if !table.ranked {
			continue
		}
		t.Run(table.name, func(t *testing.T) {
			for _, class := range []string{"A", "B", "C"} {
				if err := insertAggregate(t, pool, index, "2026-09-01", class); err != nil {
					t.Errorf("ランク %s を入れられません: %v", class, err)
				}
			}
			for _, class := range []string{"D", "a", ""} {
				if err := insertAggregate(t, pool, index, "2026-09-01", class); !isCheckViolation(err) {
					t.Errorf("ランク %q を入れた結果: %v（期待は CHECK の違反）", class, err)
				}
			}
		})
	}
}
