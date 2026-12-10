package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInvalidCredentials は、ログインできないことを表す。メールアドレスとパスワードのどちらが違うかは区別しない。
var ErrInvalidCredentials = errors.New("メールアドレスかパスワードが違います")

// 登録のないメールアドレスでも、同じだけ時間がかかるように、このハッシュと比べる
var dummyHash = sync.OnceValue(func() string {
	hash, err := HashPassword("not a real password")
	if err != nil {
		panic(err)
	}
	return hash
})

// Users は、ログインするユーザーを持つ。
type Users struct{ pool *pgxpool.Pool }

// NewUsers は、pool のユーザーを扱う。
func NewUsers(pool *pgxpool.Pool) *Users { return &Users{pool: pool} }

// Authenticate は、メールアドレスとパスワードが正しければ、ユーザーの ID を返す。
func (u *Users) Authenticate(ctx context.Context, email, password string) (int, error) {
	var userID int
	var hash string
	err := u.pool.QueryRow(ctx, "SELECT user_id, password_hash FROM users WHERE email = $1", strings.ToLower(email)).
		Scan(&userID, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		VerifyPassword(dummyHash(), password)
		return 0, ErrInvalidCredentials
	}
	if err != nil {
		return 0, fmt.Errorf("ユーザーを調べられません: %w", err)
	}
	if !VerifyPassword(hash, password) {
		return 0, ErrInvalidCredentials
	}
	return userID, nil
}

// Save は、ユーザーを作る。同じメールアドレスがあれば、パスワードを入れ替える。
func (u *Users) Save(ctx context.Context, email, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = u.pool.Exec(ctx, `INSERT INTO users (email, password_hash) VALUES ($1, $2)
		ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash`, strings.ToLower(email), hash)
	if err != nil {
		return fmt.Errorf("ユーザーを保存できません: %w", err)
	}
	return nil
}
