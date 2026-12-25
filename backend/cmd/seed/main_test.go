package main

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/dbtest"
)

// T-331: 店長を作るとき、担当の店舗がまだ配られていなければ、先にバッチを流すよう伝えて、失敗で終わる
func TestManagersNeedTheStoreToBeDelivered(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	users := func() int {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// パスワードの店長。Identity Platform を呼ぶ前に断る（呼ぶ相手を渡していない）
	err := saveManager(ctx, pool, nil, "manager@example.com", "password1", "1")
	if err == nil || !strings.Contains(err.Error(), "バッチ") {
		t.Errorf("パスワードの店長: %v", err)
	}
	// Google の店長も同じ
	err = saveGoogleUsers(ctx, pool, "someone@example.com:manager:1")
	if err == nil || !strings.Contains(err.Error(), "バッチ") {
		t.Errorf("Google の店長: %v", err)
	}
	if n := users(); n != 0 {
		t.Errorf("断ったのに、利用者が %d 人できました", n)
	}

	// 店舗が配られた後は、作れる
	if _, err := pool.Exec(ctx, `INSERT INTO regions (region_id, region_name) VALUES (1, '関東');
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (1, '新宿店', 1, 'station')`); err != nil {
		t.Fatal(err)
	}
	if err := saveGoogleUsers(ctx, pool, "someone@example.com:manager:1"); err != nil {
		t.Fatal(err)
	}
	if n := users(); n != 1 {
		t.Errorf("利用者: %d 人", n)
	}
}

// T-330: -users-only を付けない seed は、利用者を作らない（利用者は、店舗が配られた後に -users-only で作る）
func TestSeedWithoutUsersOnlyCreatesNoUsers(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	t.Setenv("DATABASE_URL", pool.Config().ConnString())
	t.Setenv("DEMO_EMAIL", "demo@example.com")
	t.Setenv("DEMO_PASSWORD", "password1")
	t.Setenv("MANAGER_EMAIL", "manager@example.com")
	t.Setenv("MANAGER_PASSWORD", "password1")
	t.Setenv("MANAGER_STORE_ID", "1")
	t.Setenv("GOOGLE_LOGIN_USERS", "someone@example.com:hq")
	t.Setenv("IDENTITY_PLATFORM_PROJECT_ID", "") // 利用者を作ろうとすれば、ここで失敗する

	if err := run(ctx, false); err != nil {
		t.Fatal(err)
	}
	var users, days int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM calendar_days)").Scan(&users, &days); err != nil {
		t.Fatal(err)
	}
	if users != 0 || days == 0 {
		t.Errorf("利用者 %d 人、日付 %d 行", users, days)
	}
}

// T-546: GOOGLE_LOGIN_USERS の形が誤っているとき、エラーには何番目の項目かだけを書き、メールアドレスなどの値は出さない
// （エラーは、本番のジョブのログに残る）
func TestGoogleLoginUsersErrorsDoNotShowTheEntry(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	for name, entry := range map[string]string{
		"役割がない":       "secret@example.com",
		"知らない役割":      "secret@example.com:admin",
		"店舗のない店長":     "secret@example.com:manager",
		"本部に店舗":       "secret@example.com:hq:1",
		"店舗の番号が数でない":  "secret@example.com:manager:secret-store",
		"項目が多い":       "secret@example.com:manager:1:2",
		"メールアドレスがない":  ":secret-role",
		"区切りの字が誤っている": "secret@example.com;hq",
	} {
		err := saveGoogleUsers(ctx, pool, "first@example.com:hq, "+entry)
		if err == nil {
			t.Errorf("%s: 成功になりました", name)
			continue
		}
		if !strings.Contains(err.Error(), "GOOGLE_LOGIN_USERS の 2 番目") {
			t.Errorf("%s: 何番目かがありません: %v", name, err)
		}
		if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "@") {
			t.Errorf("%s: 値が出ています: %v", name, err)
		}
	}
}
