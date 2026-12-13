package postgres

import (
	"testing"

	"storechat/internal/dbtest"
)

// T-183: アプリの DB に、パスワードの列がない（docs/adr/0029-identity-platform-login.md）
func TestUsersTableHasNoPasswordColumn(t *testing.T) {
	pool := dbtest.New(t)
	rows, err := pool.Query(t.Context(),
		"SELECT column_name FROM information_schema.columns WHERE table_name = 'users'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var columns []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		columns = append(columns, name)
	}
	for _, name := range columns {
		if name == "password_hash" || name == "password" {
			t.Fatalf("users に、パスワードの列があります: %v", columns)
		}
	}
	found := false
	for _, name := range columns {
		if name == "sign_in" {
			found = true
		}
	}
	if !found {
		t.Fatalf("users に sign_in の列がありません: %v", columns)
	}
}
