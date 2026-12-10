package auth_test

import (
	"strings"
	"testing"

	"storechat/internal/auth"
)

// T-09
func TestPasswordVerification(t *testing.T) {
	hash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !auth.VerifyPassword(hash, "correct horse battery staple") {
		t.Error("正しいパスワードが通りません")
	}
	for _, wrong := range []string{"", "correct horse battery stapl", "Correct horse battery staple"} {
		if auth.VerifyPassword(hash, wrong) {
			t.Errorf("違うパスワード %q が通りました", wrong)
		}
	}
}

// T-10: ADR-0007 の Argon2id（メモリ 19 MiB、繰り返し 2、並列 1）
func TestPasswordIsStoredAsArgon2idHash(t *testing.T) {
	const password = "correct horse battery staple"
	first, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(first, password) {
		t.Fatal("ハッシュに、パスワードがそのまま入っています")
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("Argon2id の設定が違います: %s", first)
	}
	second, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Error("同じパスワードのハッシュが同じです（塩が毎回変わっていない）")
	}
}

// 壊れた値が DB にあっても、通さない
func TestBrokenHashNeverVerifies(t *testing.T) {
	for _, broken := range []string{"", "plain", "$argon2id$", "$argon2id$v=19$m=19456,t=2,p=1$$", "$argon2id$v=19$m=0,t=0,p=0$AAAA$AAAA"} {
		if auth.VerifyPassword(broken, "") || auth.VerifyPassword(broken, "plain") {
			t.Errorf("壊れたハッシュ %q が通りました", broken)
		}
	}
}
