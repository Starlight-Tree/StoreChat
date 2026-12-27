package postgres

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/analytics"
	"storechat/internal/dbtest"
	"storechat/internal/preference"
)

func newUser(t *testing.T, pool *pgxpool.Pool, email string) int {
	t.Helper()
	var id int
	if err := pool.QueryRow(t.Context(), "INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id", email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func remember(t *testing.T, store *Preferences, userID int, wanted preference.Preference) preference.Preference {
	t.Helper()
	saved, err := store.Remember(t.Context(), userID, wanted)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// texts は、覚えている設定の文を、新しい順に並べたもの。
func texts(t *testing.T, store *Preferences, userID int) []string {
	t.Helper()
	list, err := store.Of(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	found := []string{}
	for _, one := range list {
		found = append(found, one.Text())
	}
	return found
}

func expectTexts(t *testing.T, store *Preferences, userID int, want ...string) {
	t.Helper()
	if got := texts(t, store, userID); !slices.Equal(got, want) {
		t.Errorf("覚えている設定: %q（期待は %q）", got, want)
	}
}

func product(word string, id int) preference.Preference {
	return preference.Preference{Kind: preference.Product, Word: word, Value: preference.Value{ProductID: id}}
}

var byStore = preference.Preference{Kind: preference.Dimension, Value: preference.Value{GroupBy: []analytics.Dimension{analytics.Store}}}

// T-613: その人ごとに、同じ聞き返しへの答えは最後の 1 つだけ。商品は、言葉ごとに 1 つ（docs/adr/0077-remembered-answers.md）
func TestTheLastAnswerIsKeptPerQuestion(t *testing.T) {
	pool := dbtest.WithFixture(t)
	store := New(pool)
	alice, bob := newUser(t, pool, "alice@example.com"), newUser(t, pool, "bob@example.com")
	expectTexts(t, store, alice)

	first := remember(t, store, alice, product("牛乳", 101))
	if first.ID == 0 || first.ProductName != "牛乳 1L" || first.RememberedAt.IsZero() {
		t.Errorf("番号・商品の名前・日時が付くはず: %+v", first)
	}
	remember(t, store, alice, product("お茶", 102))
	remember(t, store, alice, byStore)
	again := remember(t, store, alice, product("牛乳", 102))
	if again.ID != first.ID {
		t.Errorf("同じ言葉は、同じ行のはず: %d %d", first.ID, again.ID)
	}
	expectTexts(t, store, alice, "「牛乳」は、緑茶 500ml", "売上は、店舗別", "「お茶」は、緑茶 500ml")
	expectTexts(t, store, bob)
}

// T-613: 50 件を超えると、古いものから消す。比べ方は、数に入れない
func TestTheOldestAnswersAreDroppedOverTheLimit(t *testing.T) {
	pool := dbtest.WithFixture(t)
	store := New(pool)
	alice, bob := newUser(t, pool, "alice@example.com"), newUser(t, pool, "bob@example.com")
	remember(t, store, bob, product("牛乳", 101))
	if err := store.SetCompare(t.Context(), alice, analytics.PreviousYear); err != nil {
		t.Fatal(err)
	}
	for i := range preference.MaxAnswers + 2 {
		remember(t, store, alice, product(fmt.Sprintf("言葉 %d", i), 101))
	}
	got := texts(t, store, alice)
	if len(got) != preference.MaxAnswers+1 || slices.Contains(got, "「言葉 1」は、牛乳 1L") || !slices.Contains(got, "「言葉 2」は、牛乳 1L") ||
		!slices.Contains(got, "ひと月の売上は、前の年の同じ月と比べる") {
		t.Errorf("%d 件: %q", len(got), got)
	}
	expectTexts(t, store, bob, "「牛乳」は、牛乳 1L")
}

// T-613: 1 件ずつも全部も消せる。全部消しても、比べ方は残る。ほかの人のものは消せない
func TestForgetting(t *testing.T) {
	pool := dbtest.WithFixture(t)
	store := New(pool)
	alice, bob := newUser(t, pool, "alice@example.com"), newUser(t, pool, "bob@example.com")
	milk := remember(t, store, alice, product("牛乳", 101))
	remember(t, store, alice, byStore)
	remember(t, store, bob, byStore)
	if err := store.SetCompare(t.Context(), alice, analytics.PreviousMonth); err != nil {
		t.Fatal(err)
	}
	forget := func(userID int, id int64) bool {
		t.Helper()
		done, err := store.Forget(t.Context(), userID, id)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}

	if forget(bob, milk.ID) {
		t.Error("ほかの人の設定を消せています")
	}
	if !forget(alice, milk.ID) || forget(alice, milk.ID) {
		t.Error("自分の設定は 1 回だけ消せるはず")
	}
	expectTexts(t, store, alice, "ひと月の売上は、前の月と比べる", "売上は、店舗別")

	if err := store.ForgetAnswers(t.Context(), alice); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, store, alice, "ひと月の売上は、前の月と比べる")
	if err := store.SetCompare(t.Context(), alice, ""); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, store, alice)
	expectTexts(t, store, bob, "売上は、店舗別")

	if _, err := pool.Exec(t.Context(), "DELETE FROM users WHERE user_id = $1", bob); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM user_preferences").Scan(&left); err != nil || left != 0 {
		t.Errorf("ユーザーの行を消すと、一緒に消えるはず: %d %v", left, err)
	}
}
