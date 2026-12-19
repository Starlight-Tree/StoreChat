package seed_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"storechat/internal/dbtest"
	"storechat/internal/seed"
)

// T-330: seed は、アプリの DB に、日付とデータの情報だけを入れる。日次のデータ・一覧・利用者は入れない。
// 入っていれば、何もしない
func TestLoadPutsOnlyTheCalendarAndTheDatasetInfo(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	data := short()
	now := time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)
	if err := seed.Load(ctx, pool, data, now); err != nil {
		t.Fatal(err)
	}

	count := func(table string) int {
		var n int
		// 表の名前は、この下の固定の一覧だけ
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count("calendar_days"); got != len(data.Days) {
		t.Errorf("日付: %d 行（期待は %d）", got, len(data.Days))
	}
	if got := count("dataset_info"); got != 3 {
		t.Errorf("データの情報: %d 行（期待は 3）", got)
	}
	for _, table := range []string{"regions", "categories", "stores", "products", "members",
		"sales_daily", "inventory_daily", "hourly_sales", "store_daily", "member_visits", "users"} {
		if got := count(table); got != 0 {
			t.Errorf("%s に %d 行入りました", table, got)
		}
	}

	if err := seed.Load(ctx, pool, data, now.AddDate(0, 0, 1)); !errors.Is(err, seed.ErrNotEmpty) {
		t.Errorf("2 回目: %v", err)
	}
	var generatedOn string
	if err := pool.QueryRow(ctx, "SELECT info_value FROM dataset_info WHERE info_key = 'generated_on'").Scan(&generatedOn); err != nil {
		t.Fatal(err)
	}
	if generatedOn != "2026-12-20" {
		t.Errorf("作った日が変わりました: %s", generatedOn)
	}
}
