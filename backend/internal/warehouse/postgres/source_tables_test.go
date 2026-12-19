package postgres_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-312: 写せる表は、どれも DB から読める。会員と地域の一覧は、列の順のとおりに読む
func TestSourceReadsEveryTable(t *testing.T) {
	pool := dbtest.WithFixture(t)
	source := postgres.NewSource(pool)
	// fixture.sql には会員がいないので、足す
	if _, err := pool.Exec(context.Background(), "INSERT INTO members (member_id, registered_on) VALUES (2, '2026-09-01'), (1, '2025-04-30')"); err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range warehouse.Tables {
		var csv bytes.Buffer
		if table.Whole {
			_, err = source.ReadAll(context.Background(), table, &csv)
		} else {
			_, err = source.ReadMonth(context.Background(), table, month, &csv)
		}
		if err != nil {
			t.Errorf("%s: %v", table.Name, err)
		}
	}

	for name, query := range map[string]string{
		"regions": "SELECT string_agg(region_id || ',' || region_name, E'\\n' ORDER BY region_id) FROM regions",
		"members": "SELECT string_agg(member_id || ',' || to_char(registered_on, 'YYYY-MM-DD'), E'\\n' ORDER BY member_id) FROM members",
	} {
		var want string
		if err := pool.QueryRow(context.Background(), query).Scan(&want); err != nil {
			t.Fatal(err)
		}
		var csv bytes.Buffer
		if _, err := source.ReadAll(context.Background(), warehouse.Table{Name: name, Whole: true}, &csv); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSuffix(csv.String(), "\n"); got != want {
			t.Errorf("%s:\n%s\n期待:\n%s", name, got, want)
		}
	}
}
