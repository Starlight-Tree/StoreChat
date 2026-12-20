package seed_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/seed"
	"storechat/internal/warehouse"
)

func number(t *testing.T, pool *pgxpool.Pool, query string) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func writeDatabase(t *testing.T, pool *pgxpool.Pool, systems []warehouse.System) {
	t.Helper()
	if err := seed.WriteDatabase(context.Background(), pool, short(), systems); err != nil {
		t.Fatal(err)
	}
}

const inSourceSchemas = "table_schema IN ('pos', 'inventory', 'members')"

// T-352: 元の DB には、システムの名前のスキーマに表を作って入れる。全部の表に主キーがあり、外部キーはない
func TestWriteDatabaseCreatesOneSchemaPerSystem(t *testing.T) {
	pool := dbtest.New(t)
	data := short()
	writeDatabase(t, pool, warehouse.Systems)

	for table, want := range map[string]int{
		"pos.sales_daily": len(data.Sales), "pos.hourly_sales": len(data.Hourly), "pos.store_daily": len(data.StoreDays),
		"pos.stores": len(data.Stores), "pos.products": len(data.Products),
		"pos.categories": len(data.Categories), "pos.regions": len(data.Regions),
		"inventory.inventory_daily": len(data.Inventory),
		"members.member_visits":     len(data.Visits), "members.members": len(data.Members),
	} {
		if got := number(t, pool, "SELECT count(*) FROM "+table); got != int64(want) {
			t.Errorf("%s: %d 行（期待は %d）", table, got, want)
		}
	}
	var amount int64
	for _, sale := range data.Sales {
		amount += int64(sale.Amount)
	}
	if got := number(t, pool, "SELECT sum(sales_amount) FROM pos.sales_daily"); got != amount {
		t.Errorf("売上の合計: %d（期待は %d）", got, amount)
	}

	withoutKey := number(t, pool, `SELECT count(*) FROM information_schema.tables t WHERE t.`+inSourceSchemas+`
		AND NOT EXISTS (SELECT 1 FROM information_schema.table_constraints c
			WHERE c.table_schema = t.table_schema AND c.table_name = t.table_name AND c.constraint_type = 'PRIMARY KEY')`)
	if withoutKey != 0 {
		t.Errorf("主キーのない表が %d 個", withoutKey)
	}
	foreignKeys := number(t, pool, "SELECT count(*) FROM information_schema.table_constraints WHERE "+
		inSourceSchemas+" AND constraint_type = 'FOREIGN KEY'")
	if foreignKeys != 0 {
		t.Errorf("外部キーが %d 個", foreignKeys)
	}
}

// T-352: 指定したシステムだけを作る
func TestWriteDatabaseWritesOnlyTheChosenSystems(t *testing.T) {
	pool := dbtest.New(t)
	writeDatabase(t, pool, []warehouse.System{warehouse.SystemInventory})

	if got := number(t, pool, "SELECT count(*) FROM inventory.inventory_daily"); got != int64(len(short().Inventory)) {
		t.Errorf("在庫: %d 行", got)
	}
	others := number(t, pool, "SELECT count(*) FROM information_schema.schemata WHERE schema_name IN ('pos', 'members')")
	if others != 0 {
		t.Errorf("指定していないシステムのスキーマが %d 個", others)
	}
}

// T-353: 同じデータを入れ直しても、行を書き換えない。違う行は直し、余った行は消す（写しに、要らない変更を流さない）
func TestWriteDatabaseAgainChangesOnlyWhatDiffers(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	writeDatabase(t, pool, warehouse.Systems)

	// 行を書き換えると、その行の xmin が変わる
	versions := func() [3]int64 {
		return [3]int64{
			number(t, pool, "SELECT sum(xmin::text::bigint)::bigint FROM pos.sales_daily"),
			number(t, pool, "SELECT sum(xmin::text::bigint)::bigint FROM pos.stores"),
			number(t, pool, "SELECT sum(xmin::text::bigint)::bigint FROM members.member_visits"),
		}
	}
	totals := func() [3]int64 {
		return [3]int64{
			number(t, pool, "SELECT sum(customers) FROM pos.store_daily"),
			number(t, pool, "SELECT count(*) FROM members.member_visits"),
			number(t, pool, "SELECT count(*) FROM pos.regions"),
		}
	}
	before, want := versions(), totals()
	writeDatabase(t, pool, warehouse.Systems)
	if after := versions(); after != before {
		t.Errorf("同じデータなのに、行が書き換わりました: %v → %v", before, after)
	}

	for _, change := range []string{
		`UPDATE pos.store_daily SET customers = customers + 1
			WHERE (day_date, store_id) = (SELECT day_date, store_id FROM pos.store_daily ORDER BY day_date, store_id LIMIT 1)`,
		"DELETE FROM members.member_visits WHERE visit_id = (SELECT min(visit_id) FROM members.member_visits)",
		"INSERT INTO pos.regions (region_id, region_name) VALUES (999, '余り')",
	} {
		if _, err := pool.Exec(ctx, change); err != nil {
			t.Fatal(err)
		}
	}
	writeDatabase(t, pool, warehouse.Systems)
	if got := totals(); got != want {
		t.Errorf("入れ直した後: %v（期待は %v）", got, want)
	}
}
