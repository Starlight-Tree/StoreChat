package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
)

// 役割（docs/adr/0014-roles.md）
const (
	roleHeadquarters = "hq"
	roleManager      = "manager"
)

// ErrUnknownUser は、ユーザーがいないことを表す。
var ErrUnknownUser = errors.New("ユーザーがいません")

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

// StoreOf は、userID が店長なら担当の店舗を返す。本部なら nil。
func (u *Users) StoreOf(ctx context.Context, userID int) (*access.Store, error) {
	var role string
	var id *int
	var name *string
	err := u.pool.QueryRow(ctx, `SELECT u.role, s.store_id::int, s.store_name
		FROM users u LEFT JOIN stores s ON s.store_id = u.store_id WHERE u.user_id = $1`, userID).Scan(&role, &id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnknownUser
	}
	if err != nil {
		return nil, fmt.Errorf("役割を調べられません: %w", err)
	}
	// 絞らないのは、本部だと分かったときだけ
	if role == roleHeadquarters {
		return nil, nil
	}
	if id == nil || name == nil {
		return nil, errors.New("担当の店舗がありません")
	}
	return &access.Store{ID: *id, Name: *name}, nil
}

// Save は、本部のユーザーを作る。同じメールアドレスがあれば、パスワードと役割を入れ替える。
func (u *Users) Save(ctx context.Context, email, password string) error {
	return u.save(ctx, email, password, roleHeadquarters, nil)
}

// SaveManager は、storeID の店舗の店長を作る。同じメールアドレスがあれば、入れ替える。
func (u *Users) SaveManager(ctx context.Context, email, password string, storeID int) error {
	return u.save(ctx, email, password, roleManager, &storeID)
}

func (u *Users) save(ctx context.Context, email, password, role string, storeID *int) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = u.pool.Exec(ctx, `INSERT INTO users (email, password_hash, role, store_id) VALUES ($1, $2, $3, $4)
		ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash, role = EXCLUDED.role,
			store_id = EXCLUDED.store_id`, strings.ToLower(email), hash, role, storeID)
	if err != nil {
		return fmt.Errorf("ユーザーを保存できません: %w", err)
	}
	return nil
}
