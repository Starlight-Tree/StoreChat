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

// 店舗 × 月の集計の、在庫と会員の 10 列（どれも 0）
const zeros = ",0,0,0,0,0,0,0,0,0,0"

// 戻す前から DB にある行。8 月は店舗 1、9 月は店舗 1・2
const (
	oldAugust    = "2026-08-01,1,20000,100,99" + zeros + "\n"
	oldSeptember = "2026-09-01,1,1,1,1" + zeros + "\n" +
		"2026-09-01,2,2,2,2" + zeros + "\n"
)

// withOldAggregates は、e2e/fixture.sql（店舗 1・2）の DB に、戻す前の行を入れる
func withOldAggregates(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	_, err = conn.Conn().PgConn().CopyFrom(context.Background(), strings.NewReader(oldAugust+oldSeptember),
		"COPY agg_store_month FROM STDIN WITH (FORMAT csv)")
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

// storeMonths は、店舗 × 月の集計テーブルの全部の行を、年月・店舗の順の CSV で返す
func storeMonths(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var csv bytes.Buffer
	_, err = conn.Conn().PgConn().CopyTo(context.Background(), &csv,
		"COPY (SELECT * FROM agg_store_month ORDER BY year_month, store_id) TO STDOUT WITH (FORMAT csv)")
	if err != nil {
		t.Fatal(err)
	}
	return csv.String()
}

func replaceSeptember(t *testing.T, pool *pgxpool.Pool, name, csv string) (int64, error) {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return postgres.NewAggregates(pool).ReplaceAggregate(context.Background(), warehouse.Aggregate{Name: name}, month, strings.NewReader(csv))
}

// T-261: その月の分を消してから入れる。ほかの月は変わらず、流し直しても同じ
func TestReplaceAggregateReplacesOnlyTheMonthAndIsRepeatable(t *testing.T) {
	pool := withOldAggregates(t)
	// 9 月の新しい中身は、店舗 2 だけ。前からあった店舗 1 の行は、消える
	const september = "2026-09-01,2,1000,5,3" + zeros + "\n"

	for _, round := range []string{"1 回目", "流し直し"} {
		rows, err := replaceSeptember(t, pool, "agg_store_month", september)
		if err != nil {
			t.Fatalf("%s: %v", round, err)
		}
		if rows != 1 {
			t.Errorf("%s: 入れた行数 %d（期待は 1）", round, rows)
		}
		if got, want := storeMonths(t, pool), oldAugust+september; got != want {
			t.Errorf("%s: 集計テーブル:\n%s\n期待:\n%s", round, got, want)
		}
	}
}

// T-261: 途中で失敗したら、その月は前のまま（消した分も元に戻る）
func TestReplaceAggregateLeavesTheMonthAsItWasWhenItFails(t *testing.T) {
	cases := []struct {
		name string
		csv  string
	}{
		// 2 行目の店舗 9 は、店舗の一覧にない
		{"2 行目を入れられない", "2026-09-01,1,2600,14,9" + zeros + "\n" + "2026-09-01,9,1000,5,3" + zeros + "\n"},
		// 2 行目が、別の月（10 月）の行
		{"別の月の行が混ざっている", "2026-09-01,1,2600,14,9" + zeros + "\n" + "2026-10-01,2,1000,5,3" + zeros + "\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := withOldAggregates(t)

			if _, err := replaceSeptember(t, pool, "agg_store_month", c.csv); err == nil {
				t.Fatal("失敗を返しませんでした")
			}
			if got, want := storeMonths(t, pool), oldAugust+oldSeptember; got != want {
				t.Errorf("集計テーブル:\n%s\n期待（前のまま）:\n%s", got, want)
			}
		})
	}
}

// T-261: 知らない集計は、DB を変えずに断る
func TestReplaceAggregateRefusesAnUnknownAggregate(t *testing.T) {
	pool := withOldAggregates(t)

	_, err := replaceSeptember(t, pool, "users", "x\n")

	if err == nil || !strings.Contains(err.Error(), "users") {
		t.Errorf("エラー: %v（期待は、名前を付けた断り）", err)
	}
	if got, want := storeMonths(t, pool), oldAugust+oldSeptember; got != want {
		t.Errorf("集計テーブル:\n%s\n期待（前のまま）:\n%s", got, want)
	}
}
