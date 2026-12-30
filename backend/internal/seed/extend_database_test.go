package seed_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/seed"
	"storechat/internal/warehouse"
)

// 元の DB に、次の日の行を足す（docs/adr/0090-daily-synthetic-data.md）。
// もとは短いデータ（2024-02-02 まで）。30 日足すと、節分・バレンタインデーの途中から、うるう日をまたぐ

// datedTables は、日付の列がある表。足した日の行が入る
var datedTables = []string{"pos.sales_daily", "pos.hourly_sales", "pos.store_daily", "inventory.inventory_daily",
	"inventory.purchase_orders", "members.member_visits", "weather.weather_daily"}

func extendTo(t *testing.T, pool *pgxpool.Pool, until time.Time) int {
	t.Helper()
	added, err := seed.ExtendDatabase(context.Background(), pool, shortConfig(), until)
	if err != nil {
		t.Fatal(err)
	}
	return added
}

// content は、日付のある表の、行の数と中身の指紋。where は絞り込み（このファイルの固定の文字だけ）
func content(t *testing.T, pool *pgxpool.Pool, where string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range datedTables {
		var rows int64
		var digest string
		if err := pool.QueryRow(context.Background(), "SELECT count(*), coalesce(md5(string_agg(r::text, '|' ORDER BY r::text)), '') FROM "+table+
			" AS r WHERE "+where).Scan(&rows, &digest); err != nil {
			t.Fatal(err)
		}
		out[table] = fmt.Sprintf("%d 行 %s", rows, digest)
	}
	return out
}

func versions(t *testing.T, pool *pgxpool.Pool, where string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, table := range datedTables {
		out[table] = number(t, pool, "SELECT coalesce(sum(xmin::text::bigint), 0)::bigint FROM "+table+" WHERE "+where)
	}
	return out
}

const (
	fixedDays = "day_date <= '2024-02-02'"
	addedDays = "day_date > '2024-02-02'"
)

// T-753: 1 日ずつ 30 回足した結果と、30 日分を 1 回で足した結果が、同じ。前からある行は書き換えない
func TestExtendDatabaseOneDayAtATimeOrAllAtOnce(t *testing.T) {
	last := shortConfig().To
	until := last.AddDate(0, 0, 30)

	atOnce := dbtest.New(t)
	writeDatabase(t, atOnce, warehouse.Systems)
	before, written := content(t, atOnce, fixedDays), versions(t, atOnce, fixedDays)
	if added := extendTo(t, atOnce, until); added != 30 {
		t.Errorf("足した日: %d 日（30 日のはず）", added)
	}
	for table, want := range before {
		if got := content(t, atOnce, fixedDays)[table]; got != want {
			t.Errorf("%s の、前からある行が変わりました: %s → %s", table, want, got)
		}
	}
	if after := versions(t, atOnce, fixedDays); fmt.Sprint(after) != fmt.Sprint(written) {
		t.Errorf("前からある行を書き換えました: %v → %v", written, after)
	}

	oneByOne := dbtest.New(t)
	writeDatabase(t, oneByOne, warehouse.Systems)
	for date := last.AddDate(0, 0, 1); !date.After(until); date = date.AddDate(0, 0, 1) {
		if added := extendTo(t, oneByOne, date); added != 1 {
			t.Fatalf("%s: %d 日足しました（1 日のはず）", date.Format(time.DateOnly), added)
		}
	}
	got := content(t, oneByOne, addedDays)
	for table, want := range content(t, atOnce, addedDays) {
		if got[table] != want {
			t.Errorf("%s: 1 日ずつは %s、まとめては %s", table, got[table], want)
		}
	}
	if rows := number(t, atOnce, "SELECT count(DISTINCT day_date) FROM pos.sales_daily WHERE "+addedDays); rows != 30 {
		t.Errorf("売上のある、足した日: %d 日（30 日のはず）", rows)
	}
}

// T-754: 同じ日まで 2 回足しても、行が増えない。1 日の途中で失敗すると、その日の行がどの表にも残らず、次の回にその日から足せる
func TestExtendDatabaseAddsWholeDaysOnlyOnce(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	writeDatabase(t, pool, warehouse.Systems)
	last := shortConfig().To
	extendTo(t, pool, last.AddDate(0, 0, 2))
	twoDays := content(t, pool, "true")
	if added := extendTo(t, pool, last.AddDate(0, 0, 2)); added != 0 {
		t.Errorf("2 回目に %d 日足しました", added)
	}
	if again := content(t, pool, "true"); fmt.Sprint(again) != fmt.Sprint(twoDays) {
		t.Errorf("2 回目に、行が変わりました: %v → %v", twoDays, again)
	}

	// 4 日目の来店だけが入らない DB にする。3 日目までは残り、4 日目はどの表にも残らない
	for _, statement := range []string{
		`CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''入れられません''; END'`,
		`CREATE TRIGGER refuse BEFORE INSERT ON members.member_visits FOR EACH ROW WHEN (NEW.day_date = '2024-02-06') EXECUTE FUNCTION refuse()`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	added, err := seed.ExtendDatabase(ctx, pool, shortConfig(), last.AddDate(0, 0, 5))
	if err == nil || added != 1 {
		t.Fatalf("途中で失敗するはず: %d 日、%v", added, err)
	}
	for _, table := range datedTables {
		if rows := number(t, pool, "SELECT count(*) FROM "+table+" WHERE day_date > '2024-02-05'"); rows != 0 {
			t.Errorf("%s に、失敗した日の行が %d 行残りました", table, rows)
		}
	}
	if _, err := pool.Exec(ctx, "DROP TRIGGER refuse ON members.member_visits"); err != nil {
		t.Fatal(err)
	}
	if added := extendTo(t, pool, last.AddDate(0, 0, 5)); added != 2 {
		t.Errorf("直したあとに %d 日足しました（2 日のはず）", added)
	}
}

// T-755: 元の DB が空のとき・もとのデータがそろっていないとき・表の間で最後の日がずれているときは、足さずに失敗で終わる
func TestExtendDatabaseNeedsTheWholeFixedData(t *testing.T) {
	ctx := context.Background()
	until := shortConfig().To.AddDate(0, 0, 1)
	if added, err := seed.ExtendDatabase(ctx, dbtest.New(t), shortConfig(), until); err == nil || added != 0 {
		t.Errorf("空の DB なのに、%d 日足しました: %v", added, err)
	}
	for name, statement := range map[string]string{
		"もとの最後の日が無い": "DELETE FROM pos.sales_daily WHERE day_date = '2024-02-02'; DELETE FROM pos.hourly_sales WHERE day_date = '2024-02-02'; DELETE FROM pos.store_daily WHERE day_date = '2024-02-02'; DELETE FROM inventory.inventory_daily WHERE day_date = '2024-02-02'; DELETE FROM members.member_visits WHERE day_date = '2024-02-02'; DELETE FROM weather.weather_daily WHERE day_date = '2024-02-02'",
		"在庫だけ 1 日短い": "DELETE FROM inventory.inventory_daily WHERE day_date = '2024-02-02'",
		"在庫の行が欠けている": "DELETE FROM inventory.inventory_daily WHERE day_date = '2024-02-02' AND store_id = 3 AND product_id = 7",
	} {
		t.Run(name, func(t *testing.T) {
			pool := dbtest.New(t)
			writeDatabase(t, pool, warehouse.Systems)
			if _, err := pool.Exec(ctx, statement); err != nil {
				t.Fatal(err)
			}
			if added, err := seed.ExtendDatabase(ctx, pool, shortConfig(), until); err == nil || added != 0 {
				t.Errorf("%d 日足しました: %v", added, err)
			}
			if rows := number(t, pool, "SELECT count(*) FROM pos.sales_daily WHERE "+addedDays); rows != 0 {
				t.Errorf("足した日の売上が %d 行あります", rows)
			}
		})
	}
}

// T-756: 足した日の行がある DB では、元のデータへの入れ直しを断る。消してよいと言われたときだけ、足した日を消してそろえる
func TestRefillingAnExtendedDatabaseIsRefused(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	if err := seed.RefillDatabase(ctx, pool, short(), warehouse.Systems, false); err != nil {
		t.Fatalf("空の DB に入れられません: %v", err)
	}
	if err := seed.RefillDatabase(ctx, pool, short(), warehouse.Systems, false); err != nil {
		t.Fatalf("足した日が無いのに、入れ直せません: %v", err)
	}
	fixed := content(t, pool, "true")
	extendTo(t, pool, shortConfig().To.AddDate(0, 0, 2))
	extended := content(t, pool, "true")

	for _, systems := range [][]warehouse.System{warehouse.Systems, {warehouse.SystemWeather}} {
		if err := seed.RefillDatabase(ctx, pool, short(), systems, false); !errors.Is(err, seed.ErrExtended) {
			t.Errorf("%v: 断るはず: %v", systems, err)
		}
	}
	if got := content(t, pool, "true"); fmt.Sprint(got) != fmt.Sprint(extended) {
		t.Error("断ったのに、行が変わりました")
	}

	if err := seed.RefillDatabase(ctx, pool, short(), warehouse.Systems, true); err != nil {
		t.Fatal(err)
	}
	if got := content(t, pool, "true"); fmt.Sprint(got) != fmt.Sprint(fixed) {
		t.Error("消してよいと言われたのに、もとのデータにそろっていません")
	}
}
