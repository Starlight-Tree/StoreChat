package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse/postgres"
)

// T-635: 行事の日と行事の商品は、配られた分で丸ごと入れ替わる。行事の日は、暦の表（calendar_days）より先の日も入る（docs/adr/0079-event-order-deadline.md）
func TestReplaceAllReplacesTheEvents(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	writer := postgres.NewWriter(pool)
	for _, c := range []struct{ table, query, first, second string }{
		{"event_dates", "SELECT event_id || ',' || to_char(event_date, 'YYYY-MM-DD') || ',' || event_name FROM event_dates ORDER BY event_id, event_date",
			"4,2099-12-22,冬至\n5,2099-12-24,クリスマス", "5,2098-12-24,クリスマス"},
		{"event_products", "SELECT product_id || ',' || event_id || ',' || sells_before || ',' || sells_after FROM event_products ORDER BY product_id",
			"101,4,14,1\n102,5,14,1", "102,5,7,0"},
	} {
		read := func(ctx context.Context) ([]string, error) {
			rows, err := pool.Query(ctx, c.query)
			if err != nil {
				return nil, err
			}
			return pgx.CollectRows(rows, pgx.RowTo[string])
		}
		for _, csv := range []string{c.first, c.second, c.second} { // 同じ配りを繰り返しても、同じ結果になる
			if _, err := writer.ReplaceAll(ctx, tableNamed(t, c.table), strings.NewReader(csv+"\n")); err != nil {
				t.Fatalf("%s: %v", c.table, err)
			}
			if got := lines(t, ctx, read); got != csv {
				t.Errorf("%s:\n%s\n期待:\n%s", c.table, got, csv)
			}
		}
	}
}
