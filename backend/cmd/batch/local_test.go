package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/seed"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// landed は、短い期間のデータを sources と同じようにフォルダに出し、日付だけを入れた DB を用意する。
func landed(t *testing.T) (*pgxpool.Pool, string, *seed.Dataset) {
	t.Helper()
	config := seed.Default()
	config.From = time.Date(2023, time.December, 30, 0, 0, 0, 0, time.UTC)
	config.To = time.Date(2024, time.February, 2, 0, 0, 0, 0, time.UTC)
	config.Members = 500
	data := seed.Generate(config)
	dir := t.TempDir()
	if err := seed.WriteSources(context.Background(), seed.NewDir(dir), data, warehouse.Systems); err != nil {
		t.Fatal(err)
	}
	pool := dbtest.New(t)
	if err := seed.Load(context.Background(), pool, data, time.Now()); err != nil {
		t.Fatal(err)
	}
	return pool, dir, data
}

func scan(t *testing.T, pool *pgxpool.Pool, query string) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// T-332: batch local は、LANDING_DIR のファイルを、DB の一覧と日次の表に入れ、DB で直接集計して集計テーブルに入れる。
// 流し直しても同じ
func TestFillLocallyDeliversTheFilesAndAggregates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, dir, data := landed(t)
	options := runOptions{Workers: 4}

	counts := func() []int64 {
		var all []int64
		for _, table := range []string{"regions", "categories", "stores", "products", "members", "sales_daily", "inventory_daily",
			"hourly_sales", "store_daily", "member_visits", "agg_store_month", "agg_product_month", "agg_store_product_month", "agg_store_hour_month"} {
			all = append(all, scan(t, pool, "SELECT count(*) FROM "+table))
		}
		return all
	}
	if err := fillLocally(ctx, pool, dir, options); err != nil {
		t.Fatal(err)
	}
	first := counts()
	if first[2] != int64(len(data.Stores)) || first[5] != int64(len(data.Sales)) || first[9] != int64(len(data.Visits)) {
		t.Errorf("行数: %v", first)
	}
	if first[10] != int64(3*len(data.Stores)) { // 3 つの月 × 店舗
		t.Errorf("店舗 × 月の集計: %d 行", first[10])
	}
	verifier := postgres.NewVerifier(pool)
	tasks, err := warehouse.PlanAggregates(ctx, postgres.NewSource(pool), warehouse.Aggregates, false)
	if err != nil {
		t.Fatal(err)
	}
	differences, err := warehouse.VerifyAll(ctx, verifier, tasks, 4)
	if err != nil || len(differences) != 0 {
		t.Errorf("直接集計との違い: %v %v", differences, err)
	}

	if err := fillLocally(ctx, pool, dir, options); err != nil {
		t.Fatalf("流し直し: %v", err)
	}
	for i, n := range counts() {
		if n != first[i] {
			t.Errorf("流し直すと、行数が変わりました: %v → %v", first, counts())
			break
		}
	}
}

// T-333: batch local は、入れた表 × 月の件数と合計を、送り状と比べる。違うときは、表と月を付けて失敗にする
func TestFillLocallyFailsWhenTheDatabaseDiffersFromTheManifest(t *testing.T) {
	t.Parallel()
	pool, dir, _ := landed(t)
	path := filepath.Join(dir, "pos", "sales_daily", "2024-01.manifest.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest warehouse.Manifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Sums["units"]++
	changed, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, changed, 0o644); err != nil {
		t.Fatal(err)
	}

	err = fillLocally(context.Background(), pool, dir, runOptions{Workers: 4})
	if err == nil {
		t.Fatal("送り状と違うのに、成功になりました")
	}
	for _, want := range []string{"sales_daily 2024-01", "units"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
}

// T-334: sources が出したファイルを batch local が入れると、DB の表ごとの件数と合計が、生成したデータと同じになる
func TestFilledDatabaseMatchesTheGeneratedData(t *testing.T) {
	t.Parallel()
	pool, dir, data := landed(t)
	if err := fillLocally(context.Background(), pool, dir, runOptions{Workers: 4}); err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{}
	for _, r := range data.Sales {
		want["SELECT sum(units) FROM sales_daily"] += int64(r.Units)
		want["SELECT sum(sales_amount) FROM sales_daily"] += int64(r.Amount)
	}
	for _, r := range data.Inventory {
		want["SELECT sum(stock_end) FROM inventory_daily"] += int64(r.StockEnd)
		want["SELECT sum(received) FROM inventory_daily"] += int64(r.Received)
	}
	for _, r := range data.Hourly {
		want["SELECT sum(sales_amount) FROM hourly_sales"] += int64(r.Amount)
	}
	for _, r := range data.StoreDays {
		want["SELECT sum(customers) FROM store_daily"] += int64(r.Customers)
	}
	for _, r := range data.Visits {
		want["SELECT sum(amount) FROM member_visits"] += int64(r.Amount)
	}
	want["SELECT count(*) FROM products"] = int64(len(data.Products))
	want["SELECT count(*) FROM members"] = int64(len(data.Members))
	want["SELECT count(*) FROM sales_daily"] = int64(len(data.Sales))
	want["SELECT count(*) FROM member_visits"] = int64(len(data.Visits))
	for query, expected := range want {
		if got := scan(t, pool, query); got != expected {
			t.Errorf("%s: %d（期待は %d）", query, got, expected)
		}
	}
}

// T-332: 手元の置き場は、LANDING_DIR で受け取る。無ければ、失敗にする
func TestLandingDirComesFromTheEnvironment(t *testing.T) {
	dir, err := landingDir(func(string) string { return "/tmp/landing" })
	if err != nil || dir != "/tmp/landing" {
		t.Errorf("置き場: %q %v", dir, err)
	}
	if _, err := landingDir(func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "LANDING_DIR") {
		t.Errorf("エラー: %v", err)
	}
}

// copyable は、短い期間のデータを元の DB（システムの名前のスキーマ）に入れ、日付だけを入れたアプリの DB を用意する。
// 手元は、同じ DB を使う。
func copyable(t *testing.T) (*pgxpool.Pool, *seed.Dataset) {
	t.Helper()
	pool, _, data := landed(t)
	if err := seed.WriteDatabase(context.Background(), pool, data, warehouse.Systems); err != nil {
		t.Fatal(err)
	}
	return pool, data
}

// T-366: batch local は、元の DB の表をアプリの DB に写して、直接集計する。流し直しても同じ
func TestFillFromSourceCopiesTheSystemTablesAndAggregates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, data := copyable(t)
	options := runOptions{Workers: 4}

	for round := 1; round <= 2; round++ {
		if err := fillFromSource(ctx, pool, pool, options); err != nil {
			t.Fatalf("%d 回目: %v", round, err)
		}
		for query, want := range map[string]int{
			"SELECT count(*) FROM stores":          len(data.Stores),
			"SELECT count(*) FROM members":         len(data.Members),
			"SELECT count(*) FROM sales_daily":     len(data.Sales),
			"SELECT count(*) FROM inventory_daily": len(data.Inventory),
			"SELECT count(*) FROM member_visits":   len(data.Visits),
			"SELECT count(*) FROM agg_store_month": 3 * len(data.Stores),
		} {
			if got := scan(t, pool, query); got != int64(want) {
				t.Errorf("%d 回目: %s: %d（期待は %d）", round, query, got, want)
			}
		}
	}
	tasks, err := warehouse.PlanAggregates(ctx, postgres.NewSource(pool), warehouse.Aggregates, false)
	if err != nil {
		t.Fatal(err)
	}
	differences, err := warehouse.VerifyAll(ctx, postgres.NewVerifier(pool), tasks, 4)
	if err != nil || len(differences) != 0 {
		t.Errorf("直接集計との違い: %v %v", differences, err)
	}
}

// T-367: 写したあと、元の DB とアプリの DB の件数と合計を比べる。違うときは、表と月を付けて失敗にする
func TestFillFromSourceFailsWhenTheDatabaseDiffersFromTheSource(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, _ := copyable(t)
	// 入れるときに数が変わる DB にする
	for _, statement := range []string{
		// sales_amount = units * price の制約があるので、金額もそろえて変える
		"CREATE FUNCTION add_one_unit() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN NEW.units := NEW.units + 1; NEW.sales_amount := NEW.units * NEW.price; RETURN NEW; END'",
		"CREATE TRIGGER add_one_unit BEFORE INSERT ON public.sales_daily FOR EACH ROW EXECUTE FUNCTION add_one_unit()",
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	err := fillFromSource(ctx, pool, pool, runOptions{Workers: 4})
	if err == nil {
		t.Fatal("元の DB と違うのに、成功になりました")
	}
	for _, want := range []string{"元の DB と DB", "sales_daily 2024-01", "units"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
}

// T-545: 全期間を配ると、「データを作った日」が、その日（日本の日付）になる。最後の月だけを配るときは、変えない
func TestFullDeliveryRecordsTheGeneratedDate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, dir, _ := landed(t)
	generatedOn := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, "SELECT info_value FROM dataset_info WHERE info_key = 'generated_on'").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	setOld := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE dataset_info SET info_value = '2026-01-01' WHERE info_key = 'generated_on'"); err != nil {
			t.Fatal(err)
		}
	}

	japan := time.FixedZone("JST", 9*60*60)
	setOld()
	before := time.Now().In(japan).Format(time.DateOnly)
	if err := fillLocally(ctx, pool, dir, runOptions{Workers: 4}); err != nil {
		t.Fatal(err)
	}
	after := time.Now().In(japan).Format(time.DateOnly)
	if got := generatedOn(); got != before && got != after { // 途中で日付が変わったら、どちらでもよい
		t.Errorf("全期間のあと: %s（期待は %s）", got, after)
	}

	setOld()
	if err := fillLocally(ctx, pool, dir, runOptions{Workers: 4, LatestOnly: true}); err != nil {
		t.Fatal(err)
	}
	if got := generatedOn(); got != "2026-01-01" {
		t.Errorf("最後の月だけなのに、変わりました: %s", got)
	}
}
