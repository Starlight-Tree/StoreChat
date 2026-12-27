package main

import (
	"context"
	"testing"

	fbauth "firebase.google.com/go/v4/auth"

	"storechat/internal/analytics"
	"storechat/internal/authtest"
	"storechat/internal/dbtest"
	"storechat/internal/preference"
	preferencepg "storechat/internal/preference/postgres"
)

// T-614: -users-only を流すと、公開しているテストアカウント 2 つの覚えている設定は、比べ方も消える。ほかの人の分は残る（docs/adr/0077-remembered-answers.md）
func TestUsersOnlyForgetsThePreferencesOfTheTestAccounts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	client := authtest.Client(t)
	const demo, manager, visitor, password = "forget-demo@example.com", "forget-manager@example.com", "forget-visitor@example.com", "password1"
	for name, value := range map[string]string{"DATABASE_URL": pool.Config().ConnString(), "DEMO_EMAIL": "Forget-Demo@example.com", "DEMO_PASSWORD": password,
		"MANAGER_EMAIL": manager, "MANAGER_PASSWORD": password, "MANAGER_STORE_ID": "1", "GOOGLE_LOGIN_USERS": visitor + ":hq"} {
		t.Setenv(name, value)
	}
	t.Cleanup(func() {
		for _, email := range []string{demo, manager} {
			if user, err := client.GetUserByEmail(ctx, email); err == nil {
				_ = client.DeleteUser(ctx, user.UID)
			} else if !fbauth.IsUserNotFound(err) {
				t.Error(err)
			}
		}
	})
	if err := run(ctx, true); err != nil {
		t.Fatal(err)
	}

	store := preferencepg.New(pool)
	ids := map[string]int{}
	for _, email := range []string{demo, manager, visitor} {
		var id int
		if err := pool.QueryRow(ctx, "SELECT user_id FROM users WHERE email = $1", email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[email] = id
		if _, err := store.Remember(ctx, id, preference.Preference{Kind: preference.Product, Word: "牛乳", Value: preference.Value{ProductID: 101}}); err != nil {
			t.Fatal(err)
		}
		if err := store.SetCompare(ctx, id, analytics.PreviousYear); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(ctx, true); err != nil {
		t.Fatal(err)
	}
	for email, want := range map[string]int{demo: 0, manager: 0, visitor: 2} {
		left, err := store.Of(ctx, ids[email])
		if err != nil || len(left) != want {
			t.Errorf("%s: %d 件残っています（期待は %d 件）: %v", email, len(left), want, err)
		}
	}
}
