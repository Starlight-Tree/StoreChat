package main

import (
	"context"
	"testing"
	"time"
)

// T-759: 最後の月だけを配るときも、データの最後の日（2024-02-02）が「データを作った日」に追いついたら、その日（日本の日付）に書き換える
func TestLatestDeliveryMovesTheGeneratedDateOnceTheDataReachesIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, dir, _ := landed(t)
	if err := fillLocally(ctx, pool, dir, runOptions{Workers: 4}); err != nil {
		t.Fatal(err)
	}
	after := func(generatedOn string) string {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE dataset_info SET info_value = $1 WHERE info_key = 'generated_on'", generatedOn); err != nil {
			t.Fatal(err)
		}
		if err := fillLocally(ctx, pool, dir, runOptions{Workers: 4, LatestOnly: true}); err != nil {
			t.Fatal(err)
		}
		var value string
		if err := pool.QueryRow(ctx, "SELECT info_value FROM dataset_info WHERE info_key = 'generated_on'").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if got := after("2024-02-03"); got != "2024-02-03" {
		t.Errorf("データより後に作ったのに、変わりました: %s", got)
	}
	for _, old := range []string{"2024-02-02", "2024-01-15"} {
		before := time.Now().In(japan).Format(time.DateOnly)
		got := after(old)
		if today := time.Now().In(japan).Format(time.DateOnly); got != before && got != today { // 途中で日付が変わったら、どちらでもよい
			t.Errorf("作った日が %s のとき: %s（%s のはず）", old, got, today)
		}
	}
}
