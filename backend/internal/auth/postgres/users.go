// Package postgres は、ログインを許可したユーザーを PostgreSQL に持つ。パスワードは持たない（Identity Platform が持つ）。
// 型とエラーは、親の auth にある。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/auth"
)

// 役割（docs/adr/0014-roles.md）
const (
	roleHeadquarters = "hq"
	roleManager      = "manager"
)

// Users は、ログインを許可したユーザーを持つ。パスワードは持たない（Identity Platform が持つ。docs/adr/0029-identity-platform-login.md）。
type Users struct{ pool *pgxpool.Pool }

// NewUsers は、pool のユーザーを扱う。
func NewUsers(pool *pgxpool.Pool) *Users { return &Users{pool: pool} }

// UserOf は、メールアドレスのユーザー ID と入り方を返す。いなければ ErrUnknownUser。
func (u *Users) UserOf(ctx context.Context, email string) (userID int, signIn string, err error) {
	err = u.pool.QueryRow(ctx, "SELECT user_id, sign_in FROM users WHERE email = $1", strings.ToLower(email)).
		Scan(&userID, &signIn)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", auth.ErrUnknownUser
	}
	if err != nil {
		return 0, "", fmt.Errorf("ユーザーを調べられません: %w", err)
	}
	return userID, signIn, nil
}

// StoreOf は、userID が店長なら担当の店舗を返す。本部なら nil。
func (u *Users) StoreOf(ctx context.Context, userID int) (*access.Store, error) {
	var role string
	var id *int
	var name *string
	err := u.pool.QueryRow(ctx, `SELECT u.role, s.store_id::int, s.store_name
		FROM users u LEFT JOIN stores s ON s.store_id = u.store_id WHERE u.user_id = $1`, userID).Scan(&role, &id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, auth.ErrUnknownUser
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

// Save は、本部のユーザーを許可する。signIn は SignInGoogle か SignInPassword。同じメールアドレスがあれば、入り方と役割を入れ替える。
func (u *Users) Save(ctx context.Context, email, signIn string) error {
	return u.save(ctx, email, signIn, roleHeadquarters, nil)
}

// SaveManager は、storeID の店舗の店長を許可する。同じメールアドレスがあれば、入れ替える。
func (u *Users) SaveManager(ctx context.Context, email, signIn string, storeID int) error {
	return u.save(ctx, email, signIn, roleManager, &storeID)
}

// Register は、初めての Google アカウントを、本部のユーザーとして作り、その行の入り方を返す（docs/adr/0030-open-google-login.md）。
// すでに行があれば変えない。同時に届いても、できる行は 1 つ。
func (u *Users) Register(ctx context.Context, email string) (signIn string, err error) {
	email = strings.ToLower(email)
	if _, err := u.pool.Exec(ctx, `INSERT INTO users (email, sign_in, role) VALUES ($1, $2, $3)
		ON CONFLICT (email) DO NOTHING`, email, auth.SignInGoogle, roleHeadquarters); err != nil {
		return "", fmt.Errorf("ユーザーを登録できません: %w", err)
	}
	_, signIn, err = u.UserOf(ctx, email)
	return signIn, err
}

// RecordLogin は、メールアドレスのユーザーの最後のログインを、今の時刻にする（docs/adr/0030-open-google-login.md）。
func (u *Users) RecordLogin(ctx context.Context, email string) error {
	if _, err := u.pool.Exec(ctx, "UPDATE users SET last_login_at = now() WHERE email = $1", strings.ToLower(email)); err != nil {
		return fmt.Errorf("最後のログインを記録できません: %w", err)
	}
	return nil
}

// DisplayNameOf は、メールアドレスのユーザーの表示名を返す。いなければ ErrUnknownUser（docs/adr/0049-display-name.md）。
func (u *Users) DisplayNameOf(ctx context.Context, email string) (string, error) {
	var name string
	err := u.pool.QueryRow(ctx, "SELECT display_name FROM users WHERE email = $1", strings.ToLower(email)).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", auth.ErrUnknownUser
	}
	if err != nil {
		return "", fmt.Errorf("表示名を調べられません: %w", err)
	}
	return name, nil
}

// RoleOf は、メールアドレスのユーザーの役割（hq・manager）を返す。いなければ ErrUnknownUser（docs/adr/0051-role-pages.md）。
func (u *Users) RoleOf(ctx context.Context, email string) (string, error) {
	var role string
	err := u.pool.QueryRow(ctx, "SELECT role FROM users WHERE email = $1", strings.ToLower(email)).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", auth.ErrUnknownUser
	}
	if err != nil {
		return "", fmt.Errorf("役割を調べられません: %w", err)
	}
	return role, nil
}

// SetDisplayName は、userID のユーザーの表示名を変える。Google で入った人だけが変えられる。
// それ以外（共用のテストアカウント）は ErrDisplayNameLocked（docs/adr/0049-display-name.md）。name は、呼ぶ側が整えたもの。
func (u *Users) SetDisplayName(ctx context.Context, userID int, name string) error {
	tag, err := u.pool.Exec(ctx, "UPDATE users SET display_name = $2 WHERE user_id = $1 AND sign_in = $3",
		userID, name, auth.SignInGoogle)
	if err != nil {
		return fmt.Errorf("表示名を変えられません: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrDisplayNameLocked
	}
	return nil
}

// SaveDisplayName は、メールアドレスのユーザーの表示名を決める。入り方は問わない（seed が、テストアカウントの名前を入れる）。
// いなければ ErrUnknownUser（docs/adr/0049-display-name.md）。
func (u *Users) SaveDisplayName(ctx context.Context, email, name string) error {
	tag, err := u.pool.Exec(ctx, "UPDATE users SET display_name = $2 WHERE email = $1", strings.ToLower(email), name)
	if err != nil {
		return fmt.Errorf("表示名を保存できません: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrUnknownUser
	}
	return nil
}

func (u *Users) save(ctx context.Context, email, signIn, role string, storeID *int) error {
	_, err := u.pool.Exec(ctx, `INSERT INTO users (email, sign_in, role, store_id) VALUES ($1, $2, $3, $4)
		ON CONFLICT (email) DO UPDATE SET sign_in = EXCLUDED.sign_in, role = EXCLUDED.role,
			store_id = EXCLUDED.store_id`, strings.ToLower(email), signIn, role, storeID)
	if err != nil {
		return fmt.Errorf("ユーザーを保存できません: %w", err)
	}
	return nil
}
