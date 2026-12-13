package analytics_test

import (
	"context"
	"reflect"
	"testing"

	"storechat/internal/domain/analytics"

	adapter "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

// T-39
func TestNamesMapToIDs(t *testing.T) {
	sales := adapter.NewSales(dbtest.WithFixture(t))

	cases := map[string][]analytics.Entity{
		"新宿":     {{Kind: analytics.StoreEntity, ID: 1, Name: "新宿店"}},
		"渋谷店":    {{Kind: analytics.StoreEntity, ID: 2, Name: "渋谷店"}},
		"関東":     {{Kind: analytics.RegionEntity, ID: 1, Name: "関東"}},
		"牛乳":     {{Kind: analytics.ProductEntity, ID: 101, Name: "牛乳 1L"}},
		"緑茶":     {{Kind: analytics.ProductEntity, ID: 102, Name: "緑茶 500ml"}},
		"存在しない名": {},
		// 空の文字や、検索の記号は、何にでも当てはめない
		"":  {},
		" ": {},
		"%": {},
		"_": {},
	}
	for name, want := range cases {
		got, err := sales.Find(context.Background(), name)
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		if len(got) == 0 && len(want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v", name, got)
		}
	}
}
