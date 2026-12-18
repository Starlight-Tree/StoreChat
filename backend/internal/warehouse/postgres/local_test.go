package postgres_test

import (
	"context"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-288: 手元の集計は、BigQuery を使わず、DB で直接集計した値を、戻す流れで集計テーブルに入れる。
// 入れたあとの突き合わせは違いが 0 で、流し直しても同じ
func TestDirectFillsTheAggregateTablesWithoutBigQuery(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	tasks, err := warehouse.PlanAggregates(ctx, postgres.NewSource(pool), warehouse.Aggregates, false)
	if err != nil {
		t.Fatal(err)
	}
	// 既知のデータ（e2e/fixture.sql）の売上は、2026-08 から 2026-12 まで
	if want := len(warehouse.Aggregates) * 5; len(tasks) != want {
		t.Fatalf("仕事の数: %d（期待は %d）", len(tasks), want)
	}

	var first int64
	for round := 1; round <= 2; round++ {
		rows, err := warehouse.WriteBackAll(ctx, postgres.NewDirect(pool), postgres.NewAggregates(pool), tasks, 2)
		if err != nil {
			t.Fatalf("%d 回目: %v", round, err)
		}
		if round == 1 {
			first = rows
		} else if rows != first {
			t.Errorf("流し直すと、入れた行数が変わりました（%d 行 → %d 行）", first, rows)
		}

		var stored int64
		for _, aggregate := range warehouse.Aggregates {
			var n int64
			// 表名は、上の決まった一覧から入れる
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+aggregate.Name).Scan(&n); err != nil {
				t.Fatal(err)
			}
			stored += n
		}
		if stored != rows {
			t.Errorf("%d 回目: 集計テーブルは %d 行（入れたのは %d 行）。流し直しても、増えてはいけない", round, stored, rows)
		}

		verifier := postgres.NewVerifier(pool)
		for _, task := range tasks {
			differences, err := verifier.Verify(ctx, task.Aggregate, task.Month)
			if err != nil {
				t.Fatal(err)
			}
			if differences != 0 {
				t.Errorf("%d 回目: %s %s が、直接集計と %d 行違います", round, task.Aggregate.Name, task.Month, differences)
			}
		}
	}
}
