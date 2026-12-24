package postgres

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
)

func newUser(t *testing.T, pool *pgxpool.Pool, email string) int {
	t.Helper()
	var id int
	if err := pool.QueryRow(t.Context(), "INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id", email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func metricsOf(t *testing.T, store *Metrics, userID int) []string {
	t.Helper()
	got, err := store.MetricsOf(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// T-502: 追っている指標を、その人ごとに覚える（docs/adr/0068-home-briefing.md）。
// 覚えていなければ初めの 4 つ。覚え直すと、その並び。別の人の分は変わらない
func TestMetricsRememberedPerUser(t *testing.T) {
	pool := dbtest.New(t)
	store := NewMetrics(pool)
	alice := newUser(t, pool, "alice@example.com")
	bob := newUser(t, pool, "bob@example.com")

	initial := []string{"sales", "customers", "spend", "risk"}
	if got := metricsOf(t, store, alice); !slices.Equal(got, initial) {
		t.Fatalf("覚えていないときの指標 = %v, want %v", got, initial)
	}

	if err := store.SetMetrics(t.Context(), alice, []string{"repeat", "sales"}); err != nil {
		t.Fatal(err)
	}
	if got, want := metricsOf(t, store, alice), []string{"repeat", "sales"}; !slices.Equal(got, want) {
		t.Fatalf("覚えた指標 = %v, want %v", got, want)
	}

	if err := store.SetMetrics(t.Context(), alice, []string{"stockout", "risk", "customers", "spend"}); err != nil {
		t.Fatal(err)
	}
	if got, want := metricsOf(t, store, alice), []string{"stockout", "risk", "customers", "spend"}; !slices.Equal(got, want) {
		t.Fatalf("覚え直した指標 = %v, want %v", got, want)
	}

	if got := metricsOf(t, store, bob); !slices.Equal(got, initial) {
		t.Fatalf("別の人の指標 = %v, want %v", got, initial)
	}
}
