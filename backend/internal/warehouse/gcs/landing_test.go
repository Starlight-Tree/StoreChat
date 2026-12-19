package gcs_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/gcs"
)

const bucket = "test-bucket"

// fakeStorage は、Cloud Storage の代わりの偽のサーバー。一覧と、中身の読み出しに答える。
func fakeStorage(t *testing.T, objects map[string]string) *storage.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/storage/v1/b/"+bucket+"/o" {
			var names []string
			for name := range objects {
				if strings.HasPrefix(name, r.URL.Query().Get("prefix")) {
					names = append(names, name)
				}
			}
			slices.Sort(names)
			items := []map[string]string{}
			for _, name := range names {
				items = append(items, map[string]string{"bucket": bucket, "name": name})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "storage#objects", "items": items})
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, "/"+bucket+"/")
		if content, found := objects[name]; r.Method == http.MethodGet && ok && found {
			_, _ = io.WriteString(w, content)
			return
		}
		if r.Method != http.MethodGet || !ok {
			t.Errorf("知らない依頼です: %s %s", r.Method, r.URL)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	client, err := storage.NewClient(context.Background(), option.WithEndpoint(server.URL+"/storage/v1/"), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func table(t *testing.T, name string) warehouse.Table {
	t.Helper()
	table, err := warehouse.ParseTable(name)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// T-314: 置き場にある月と、送り状の中身を、Cloud Storage からも同じように読む
func TestLandingReadsMonthsAndManifestsFromABucket(t *testing.T) {
	landing := gcs.NewLanding(fakeStorage(t, map[string]string{
		"pos/sales_daily/2026-09.csv":           "x",
		"pos/sales_daily/2026-09.manifest.json": `{"rows":2,"sums":{"units":14}}`,
		"pos/sales_daily/2025-12.csv":           "x",
		"pos/sales_daily/2025-12.manifest.json": `{"rows":1}`,
		"pos/stores/all.csv":                    "x",
		"pos/stores/all.manifest.json":          `{"rows":10}`,
		"pos/products/all.csv":                  "x",
	}), bucket)
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	found, err := landing.Months(context.Background(), table(t, "sales_daily"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].String() != "2025-12" || found[1].String() != "2026-09" {
		t.Errorf("月: %v", found)
	}
	if whole, err := landing.Months(context.Background(), table(t, "stores")); err != nil || len(whole) != 1 || whole[0] != (warehouse.Month{}) {
		t.Errorf("一覧の表: %v %v", whole, err)
	}
	if none, err := landing.Months(context.Background(), table(t, "categories")); err != nil || len(none) != 0 {
		t.Errorf("ファイルがない表: %v %v", none, err)
	}
	if _, err := landing.Months(context.Background(), table(t, "products")); err == nil || !strings.Contains(err.Error(), "products") {
		t.Errorf("送り状が無いデータのファイル: %v", err)
	}

	manifest, err := landing.Manifest(context.Background(), table(t, "sales_daily"), month)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Rows != 2 || manifest.Sums["units"] != 14 {
		t.Errorf("送り状: %+v", manifest)
	}
	if _, err := landing.Manifest(context.Background(), table(t, "categories"), warehouse.Month{}); err == nil {
		t.Error("送り状が無いのに、成功になりました")
	}
	if got, want := landing.Location(table(t, "sales_daily"), month), "gs://test-bucket/pos/sales_daily/2026-09.csv"; got != want {
		t.Errorf("場所: %s（期待は %s）", got, want)
	}
}
