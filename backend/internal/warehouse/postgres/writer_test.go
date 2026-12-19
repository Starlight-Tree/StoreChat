package postgres_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

func tableNamed(t *testing.T, name string) warehouse.Table {
	t.Helper()
	table, err := warehouse.ParseTable(name)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func monthOf(t *testing.T, text string) warehouse.Month {
	t.Helper()
	month, err := warehouse.ParseMonth(text)
	if err != nil {
		t.Fatal(err)
	}
	return month
}

// readColumns は、比べるために読む列と並び（置き場のファイルと同じ形にする）。
var readColumns = map[string]struct{ columns, date, order string }{
	"sales_daily":     {"to_char(day_date, 'YYYY-MM-DD'), store_id, product_id, units, price, sales_amount, on_promotion::text", "day_date", "1, 2, 3"},
	"inventory_daily": {"to_char(day_date, 'YYYY-MM-DD'), store_id, product_id, stock_end, received, stocked_out::text", "day_date", "1, 2, 3"},
	"store_daily":     {"to_char(day_date, 'YYYY-MM-DD'), store_id, customers", "day_date", "1, 2"},
	"hourly_sales":    {"to_char(day_date, 'YYYY-MM-DD'), store_id, hour, sales_amount", "day_date", "1, 2, 3"},
	"member_visits":   {"visit_id, member_id, to_char(day_date, 'YYYY-MM-DD'), store_id, amount", "day_date", "1"},
	"stores":          {"store_id, store_name, region_id, location_type", "", "1"},
	"products":        {"product_id, product_name, category_id, base_price", "", "1"},
	"categories":      {"category_id, category_name", "", "1"},
	"regions":         {"region_id, region_name", "", "1"},
	"members":         {"member_id, to_char(registered_on, 'YYYY-MM-DD')", "", "1"},
}

// readTable は、表のその月（一覧の表は全部）を、見出しなしの CSV で返す。
func readTable(t *testing.T, pool *pgxpool.Pool, name, month string) string {
	t.Helper()
	read := readColumns[name]
	query := "SELECT " + read.columns + " FROM " + name
	if read.date != "" {
		m := monthOf(t, month)
		query += fmt.Sprintf(" WHERE %s >= '%s' AND %s < '%s'", read.date, m.Start().Format(time.DateOnly), read.date, m.End().Format(time.DateOnly))
	}
	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var csv bytes.Buffer
	if _, err := conn.Conn().PgConn().CopyTo(context.Background(), &csv, "COPY ("+query+" ORDER BY "+read.order+") TO STDOUT WITH (FORMAT csv)"); err != nil {
		t.Fatal(err)
	}
	return csv.String()
}

// withVisits は、fixture に、会員と来店を足した DB。
func withVisits(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO members (member_id, registered_on) VALUES (1, '2025-04-30'), (2, '2026-09-01');
		INSERT INTO member_visits (visit_id, member_id, day_date, store_id, amount) VALUES (1, 1, '2026-09-01', 1, 500)`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

// T-324: 日次の表は、その月の分を消してから入れる。ほかの月は変わらず、流し直しても同じ。途中で失敗したら、その月は前のまま
func TestReplaceMonthReplacesOnlyThatMonth(t *testing.T) {
	ctx := context.Background()
	pool := withVisits(t)
	writer := postgres.NewWriter(pool)
	table, september := tableNamed(t, "sales_daily"), monthOf(t, "2026-09")
	august := readTable(t, pool, "sales_daily", "2026-08")
	before := readTable(t, pool, "sales_daily", "2026-09")

	const delivered = "2026-09-01,1,101,3,200,600,false\n2026-09-30,2,102,1,150,150,true\n"
	for round := 1; round <= 2; round++ {
		rows, err := writer.ReplaceMonth(ctx, table, september, strings.NewReader(delivered))
		if err != nil {
			t.Fatalf("%d 回目: %v", round, err)
		}
		if got := readTable(t, pool, "sales_daily", "2026-09"); rows != 2 || got != delivered {
			t.Errorf("%d 回目: %d 行\n%s", round, rows, got)
		}
		if got := readTable(t, pool, "sales_daily", "2026-08"); got != august {
			t.Errorf("%d 回目: 8 月が変わりました\n%s", round, got)
		}
	}
	if before == delivered {
		t.Fatal("テストの前提が違います")
	}

	for name, csv := range map[string]string{
		"途中の行が制約に反する": "2026-09-01,1,101,3,200,600,false\n2026-09-30,1,101,3,200,1,false\n",
		"別の月の行が混ざる":   "2026-09-01,1,101,3,200,600,false\n2026-08-31,2,102,1,150,150,false\n",
	} {
		if _, err := writer.ReplaceMonth(ctx, table, september, strings.NewReader(csv)); err == nil {
			t.Errorf("%s: 成功になりました", name)
		}
		if got := readTable(t, pool, "sales_daily", "2026-09"); got != delivered {
			t.Errorf("%s: 9 月が変わりました\n%s", name, got)
		}
	}
}

// T-324: 日次の表は、どれも、写す元と同じ列の順の CSV を入れられる
func TestReplaceMonthAcceptsEveryMonthlyTable(t *testing.T) {
	pool := withVisits(t)
	writer := postgres.NewWriter(pool)
	for _, name := range []string{"sales_daily", "inventory_daily", "store_daily", "hourly_sales", "member_visits"} {
		before := readTable(t, pool, name, "2026-09")
		if _, err := writer.ReplaceMonth(context.Background(), tableNamed(t, name), monthOf(t, "2026-09"), strings.NewReader(before)); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := readTable(t, pool, name, "2026-09"); got != before {
			t.Errorf("%s が変わりました:\n%s\n前:\n%s", name, got, before)
		}
	}
}

// T-325: 一覧の表は、番号で上書きし、行を消さない。ほかの表から指されていても、失敗しない。
// 配られた一覧に無い番号の行は、そのまま残る
func TestReplaceAllUpsertsByIDWithoutDeleting(t *testing.T) {
	ctx := context.Background()
	pool := withVisits(t)
	writer := postgres.NewWriter(pool)

	// 店舗 1 は名前を直し、99 を足す。店舗 2（売上と予測から指されている）は、配らない
	const stores = "1,新宿東口店,1,station\n99,新しい店,1,suburb\n"
	for round := 1; round <= 2; round++ {
		rows, err := writer.ReplaceAll(ctx, tableNamed(t, "stores"), strings.NewReader(stores))
		if err != nil || rows != 2 {
			t.Fatalf("%d 回目: %d 行 %v", round, rows, err)
		}
		if got, want := readTable(t, pool, "stores", ""), "1,新宿東口店,1,station\n2,渋谷店,1,station\n99,新しい店,1,suburb\n"; got != want {
			t.Errorf("%d 回目:\n%s\n期待:\n%s", round, got, want)
		}
	}
	for _, name := range []string{"products", "categories", "regions", "members"} {
		before := readTable(t, pool, name, "")
		if _, err := writer.ReplaceAll(ctx, tableNamed(t, name), strings.NewReader(before)); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := readTable(t, pool, name, ""); got != before {
			t.Errorf("%s が変わりました:\n%s", name, got)
		}
	}

	// 番号を指定して入れた後も、自動の採番は、いちばん大きい番号の次になる
	var id int
	if err := pool.QueryRow(ctx, "INSERT INTO stores (store_name, region_id, location_type) VALUES ('次の店', 1, 'station') RETURNING store_id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != 100 {
		t.Errorf("次の番号: %d（期待は 100）", id)
	}
}
