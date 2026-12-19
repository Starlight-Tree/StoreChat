package files_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/files"
)

func landingWith(t *testing.T, contents map[string]string) (string, *files.Landing) {
	t.Helper()
	root := t.TempDir()
	for name, content := range contents {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, files.NewLanding(root)
}

func table(t *testing.T, name string) warehouse.Table {
	t.Helper()
	table, err := warehouse.ParseTable(name)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func months(t *testing.T, landing *files.Landing, name string) (string, error) {
	t.Helper()
	found, err := landing.Months(context.Background(), table(t, name))
	var texts []string
	for _, month := range found {
		texts = append(texts, month.String())
	}
	return strings.Join(texts, " "), err
}

// T-313: 置き場にある月を、送り状の名前から読む。フォルダや表が無ければ、何もない
func TestLandingListsTheMonthsThatHaveAManifest(t *testing.T) {
	_, landing := landingWith(t, map[string]string{
		"pos/sales_daily/2026-09.csv":           "x",
		"pos/sales_daily/2026-09.manifest.json": `{"rows":1}`,
		"pos/sales_daily/2025-12.csv":           "x",
		"pos/sales_daily/2025-12.manifest.json": `{"rows":1}`,
		"pos/sales_daily/memo.txt":              "x",
		"pos/stores/all.csv":                    "x",
		"pos/stores/all.manifest.json":          `{"rows":1}`,
	})
	for name, want := range map[string]string{
		"sales_daily": "2025-12 2026-09",
		"stores":      "0001-01", // 一覧の表は、月がゼロ値の 1 つ
		"products":    "",
	} {
		got, err := months(t, landing, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s: %q（期待は %q）", name, got, want)
		}
	}
}

// T-313: 送り状が無いデータのファイルがあれば、表と月を付けたエラーを返す
func TestLandingRefusesADataFileWithoutAManifest(t *testing.T) {
	_, landing := landingWith(t, map[string]string{
		"pos/sales_daily/2026-08.csv":           "x",
		"pos/sales_daily/2026-08.manifest.json": `{"rows":1}`,
		"pos/sales_daily/2026-09.csv":           "x",
		"pos/stores/all.csv":                    "x",
	})
	for name, wants := range map[string][]string{"sales_daily": {"sales_daily", "2026-09"}, "stores": {"stores"}} {
		_, err := months(t, landing, name)
		if err == nil {
			t.Errorf("%s: 成功になりました", name)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: エラーに %q がありません: %v", name, want, err)
			}
		}
	}
}

// T-313: 送り状の中身を読み、データのファイルの場所を返す
func TestLandingReadsTheManifestAndGivesTheLocation(t *testing.T) {
	root, landing := landingWith(t, map[string]string{
		"pos/sales_daily/2026-09.manifest.json": `{"rows":2,"sums":{"units":14,"sales_amount":2600}}`,
		"pos/stores/all.manifest.json":          `{"rows":`,
	})
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := landing.Manifest(context.Background(), table(t, "sales_daily"), month)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Rows != 2 || manifest.Sums["units"] != 14 || manifest.Sums["sales_amount"] != 2600 {
		t.Errorf("送り状: %+v", manifest)
	}
	if got, want := landing.Location(table(t, "sales_daily"), month), filepath.Join(root, "pos", "sales_daily", "2026-09.csv"); got != want {
		t.Errorf("場所: %s（期待は %s）", got, want)
	}
	for _, name := range []string{"stores", "products"} { // 壊れた送り状と、無い送り状
		if _, err := landing.Manifest(context.Background(), table(t, name), warehouse.Month{}); err == nil {
			t.Errorf("%s: 読めないのに、成功になりました", name)
		}
	}
}
