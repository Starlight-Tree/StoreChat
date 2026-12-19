package seed_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/seed"
	"storechat/internal/warehouse"
)

// ファイルの分け方を見るための、短い期間のデータ。3 つの月にまたがる
func shortConfig() seed.Config {
	config := seed.Default()
	config.From = time.Date(2023, time.December, 30, 0, 0, 0, 0, time.UTC)
	config.To = time.Date(2024, time.February, 2, 0, 0, 0, 0, time.UTC)
	config.Members = 500
	return config
}

var short = sync.OnceValue(func() *seed.Dataset { return seed.Generate(shortConfig()) })

var shortMonths = []string{"2023-12", "2024-01", "2024-02"}

// 月ごとの表と、一覧の表（どれも「システム/表」）
var (
	monthlyTables = []string{"pos/sales_daily", "pos/hourly_sales", "pos/store_daily", "inventory/inventory_daily", "members/member_visits"}
	wholeTables   = []string{"pos/stores", "pos/products", "pos/categories", "pos/regions", "members/members"}
)

// memoryStore は、置き先の偽物。置いた順と、中身を覚える。
type memoryStore struct {
	names []string
	files map[string][]byte
}

func (s *memoryStore) Put(_ context.Context, name string, content []byte) error {
	s.names = append(s.names, name)
	s.files[name] = slices.Clone(content)
	return nil
}

func writeSources(t *testing.T, data *seed.Dataset, systems ...warehouse.System) *memoryStore {
	t.Helper()
	store := &memoryStore{files: map[string][]byte{}}
	if err := seed.WriteSources(context.Background(), store, data, systems); err != nil {
		t.Fatal(err)
	}
	return store
}

// dataFiles は、置かれたデータのファイル（CSV）の名前。
func dataFiles(store *memoryStore) []string {
	var names []string
	for name := range store.files {
		if strings.HasSuffix(name, ".csv") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// readCSV は、ファイルを、見出しと行に分けて読む。列の数がそろっていなければ、失敗する。
func readCSV(t *testing.T, store *memoryStore, name string) (header []string, rows [][]string) {
	t.Helper()
	content, ok := store.files[name]
	if !ok {
		t.Fatalf("%s がありません", name)
	}
	records, err := csv.NewReader(strings.NewReader(string(content))).ReadAll()
	if err != nil {
		t.Fatalf("%s を CSV として読めません: %v", name, err)
	}
	if len(records) == 0 {
		t.Fatalf("%s に見出しの行がありません", name)
	}
	return records[0], records[1:]
}

// T-304
func TestSourceFilesAreSplitBySystem(t *testing.T) {
	var want []string
	for _, table := range monthlyTables {
		for _, month := range shortMonths {
			want = append(want, table+"/"+month+".csv")
		}
	}
	for _, table := range wholeTables {
		want = append(want, table+"/all.csv")
	}
	slices.Sort(want)

	got := dataFiles(writeSources(t, short(), warehouse.Systems...))
	if !slices.Equal(got, want) {
		t.Errorf("ファイル:\n%s\n欲しいのは:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	only := writeSources(t, short(), warehouse.SystemInventory)
	if len(only.names) == 0 {
		t.Error("在庫だけを選ぶと、何も出ません")
	}
	for _, name := range only.names {
		if !strings.HasPrefix(name, "inventory/") {
			t.Errorf("在庫だけを選んだのに、%s が出ました", name)
		}
	}
}

// T-305
func TestMonthlySourceFilesHoldOnlyTheirMonth(t *testing.T) {
	data := short()
	store := writeSources(t, data, warehouse.Systems...)
	rowCounts := map[string]int{
		"pos/sales_daily":           len(data.Sales),
		"pos/hourly_sales":          len(data.Hourly),
		"pos/store_daily":           len(data.StoreDays),
		"inventory/inventory_daily": len(data.Inventory),
		"members/member_visits":     len(data.Visits),
	}
	edges := []string{"2023-12-30", "2023-12-31", "2024-01-01", "2024-01-31", "2024-02-01", "2024-02-02"}

	for _, table := range monthlyTables {
		total := 0
		seen := map[string]bool{}
		days := map[string]bool{}
		for _, month := range shortMonths {
			header, rows := readCSV(t, store, table+"/"+month+".csv")
			date := slices.Index(header, "day_date")
			if date < 0 {
				t.Fatalf("%s に day_date の列がありません: %v", table, header)
			}
			for _, row := range rows {
				if !strings.HasPrefix(row[date], month+"-") {
					t.Fatalf("%s の %s のファイルに、%s の行があります", table, month, row[date])
				}
				seen[strings.Join(row, ",")] = true
				days[row[date]] = true
			}
			total += len(rows)
		}
		if total != rowCounts[table] || len(seen) != total {
			t.Errorf("%s: %d 行（重なりを除くと %d 行）。%d 行のはず", table, total, len(seen), rowCounts[table])
		}
		for _, day := range edges {
			if !days[day] {
				t.Errorf("%s: %s の行がありません", table, day)
			}
		}
	}
}

// T-306
func TestSourceFilesAreCSVInTableColumnOrder(t *testing.T) {
	data := short()
	store := writeSources(t, data, warehouse.Systems...)

	headers := map[string]string{
		"pos/sales_daily/2023-12.csv":           "day_date,store_id,product_id,units,price,sales_amount,on_promotion",
		"pos/hourly_sales/2023-12.csv":          "day_date,store_id,hour,sales_amount",
		"pos/store_daily/2023-12.csv":           "day_date,store_id,customers",
		"pos/stores/all.csv":                    "store_id,store_name,region_id,location_type",
		"pos/products/all.csv":                  "product_id,product_name,category_id,base_price",
		"pos/categories/all.csv":                "category_id,category_name",
		"pos/regions/all.csv":                   "region_id,region_name",
		"inventory/inventory_daily/2023-12.csv": "day_date,store_id,product_id,stock_end,received,stocked_out",
		"members/member_visits/2023-12.csv":     "visit_id,member_id,day_date,store_id,amount",
		"members/members/all.csv":               "member_id,registered_on",
	}
	for name, want := range headers {
		header, _ := readCSV(t, store, name)
		if got := strings.Join(header, ","); got != want {
			t.Errorf("%s の見出し: %s（欲しいのは %s）", name, got, want)
		}
	}

	sale, stock, visit, member := data.Sales[0], data.Inventory[0], data.Visits[0], data.Members[0]
	firstRows := map[string]string{
		"pos/sales_daily/2023-12.csv": fmt.Sprintf("2023-12-30,%d,%d,%d,%d,%d,%t",
			sale.StoreID, sale.ProductID, sale.Units, sale.Price, sale.Amount, sale.OnPromotion),
		"inventory/inventory_daily/2023-12.csv": fmt.Sprintf("2023-12-30,%d,%d,%d,%d,%t",
			stock.StoreID, stock.ProductID, stock.StockEnd, stock.Received, stock.StockedOut),
		"members/member_visits/2023-12.csv": fmt.Sprintf("%d,%d,2023-12-30,%d,%d",
			visit.ID, visit.MemberID, visit.StoreID, visit.Amount),
		"members/members/all.csv": fmt.Sprintf("%d,%s", member.ID, member.RegisteredOn.Format(time.DateOnly)),
	}
	for name, want := range firstRows {
		_, rows := readCSV(t, store, name)
		if len(rows) == 0 {
			t.Fatalf("%s に行がありません", name)
		}
		if got := strings.Join(rows[0], ","); got != want {
			t.Errorf("%s の 1 行目: %s（欲しいのは %s）", name, got, want)
		}
	}

	// 名前にカンマや引用符があっても、1 つの列のまま
	changed := *data
	changed.Products = slices.Clone(data.Products)
	changed.Products[0].Name = `緑茶,"特" 500ml`
	_, rows := readCSV(t, writeSources(t, &changed, warehouse.SystemPOS), "pos/products/all.csv")
	if got := rows[0][1]; got != changed.Products[0].Name {
		t.Errorf("商品の名前: %q（欲しいのは %q）", got, changed.Products[0].Name)
	}
}

// T-306: 手元のフォルダでも、名前のとおりの場所に置く
func TestDirPutsFilesUnderItsNames(t *testing.T) {
	root := t.TempDir()
	dir := seed.NewDir(root)
	for _, content := range []string{"first\n", "second\n"} {
		if err := dir.Put(context.Background(), "pos/sales_daily/2026-09.csv", []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.Join(root, "pos", "sales_daily", "2026-09.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "second\n" {
		t.Errorf("中身: %q", got)
	}
	entries, err := os.ReadDir(filepath.Join(root, "pos", "sales_daily"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("作業用のファイルが残っています: %v", entries)
	}
}
