package main

import (
	"context"
	"testing"

	fbauth "firebase.google.com/go/v4/auth"

	"storechat/internal/authtest"
	"storechat/internal/dbtest"
)

// T-543: -users-only を流し直すと、公開しているテストアカウントは、パスワードを変えられていても、消されていても、元のパスワードで入れる
func TestUsersOnlyRestoresTheTestAccounts(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	client := authtest.Client(t)
	const email, password = "restore-demo@example.com", "password1"
	t.Setenv("DATABASE_URL", pool.Config().ConnString())
	t.Setenv("DEMO_EMAIL", email)
	t.Setenv("DEMO_PASSWORD", password)
	t.Setenv("MANAGER_EMAIL", "")
	t.Setenv("MANAGER_PASSWORD", "")
	t.Setenv("GOOGLE_LOGIN_USERS", "")
	uid := func() string {
		user, err := client.GetUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		return user.UID
	}
	restore := func() {
		if err := run(ctx, true); err != nil {
			t.Fatal(err)
		}
		authtest.SignInWithPassword(t, email, password) // 入れなければ、ここで失敗する
	}
	restore()
	t.Cleanup(func() { _ = client.DeleteUser(ctx, uid()) })

	if _, err := client.UpdateUser(ctx, uid(), (&fbauth.UserToUpdate{}).Password("changed-by-visitor")); err != nil {
		t.Fatal(err)
	}
	restore()

	if err := client.DeleteUser(ctx, uid()); err != nil {
		t.Fatal(err)
	}
	restore()

	var users int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email = $1", email).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 1 {
		t.Errorf("利用者の行: %d", users)
	}
}
