package warehouse_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-361: そろっていれば、何も返さない。違えば、表と月と、両方の値を返す
func TestCheckCopiedReportsTheTablesAndMonthsThatDiffer(t *testing.T) {
	same, err := warehouse.CheckCopied(context.Background(), &laggingTotaler{}, &laggingTotaler{}, storeDays(t), 1)
	if err != nil || len(same) != 0 {
		t.Errorf("そろっているのに: %v %v", same, err)
	}

	differences, err := warehouse.CheckCopied(context.Background(), &laggingTotaler{}, &laggingTotaler{behind: 1}, storeDays(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(differences) != 1 || differences[0].Label != "store_daily 2026-09" {
		t.Fatalf("違い: %+v", differences)
	}
	items := strings.Join(differences[0].Items, " ")
	for _, want := range []string{"元の DB 10", "BigQuery 9", "customers"} {
		if !strings.Contains(items, want) {
			t.Errorf("%q がありません: %s", want, items)
		}
	}
}
