// Package postgres は、その人の覚えている設定を、アプリの DB に覚える（docs/adr/0077-remembered-answers.md）。
package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/analytics"
	"storechat/internal/preference"
)

// Preferences は、表 user_preferences。
type Preferences struct {
	pool *pgxpool.Pool
}

// New は、pool の DB に覚える Preferences を作る。
func New(pool *pgxpool.Pool) *Preferences { return &Preferences{pool: pool} }

// Of は、userID の人の覚えている設定を、新しい順に返す。
func (p *Preferences) Of(ctx context.Context, userID int) ([]preference.Preference, error) {
	rows, err := p.pool.Query(ctx, `SELECT u.preference_id, u.kind, u.word, u.value, coalesce(p.product_name, ''), u.remembered_at
		FROM user_preferences u LEFT JOIN products p ON p.product_id = (u.value->>'product_id')::integer
		WHERE u.user_id = $1 ORDER BY u.remembered_at DESC, u.preference_id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("覚えている設定を読めません: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (one preference.Preference, err error) {
		err = row.Scan(&one.ID, &one.Kind, &one.Word, &one.Value, &one.ProductName, &one.RememberedAt)
		return one, err
	})
	if err != nil {
		return nil, fmt.Errorf("覚えている設定を読めません: %w", err)
	}
	return found, nil
}

// Remember は、userID の人の設定を覚え、番号・商品の名前・日時を付けて返す。同じ種類と言葉の設定は、上書きする。
// 聞き返しへの答えが MaxAnswers 件を超えたら、古いものから消す。
func (p *Preferences) Remember(ctx context.Context, userID int, wanted preference.Preference) (preference.Preference, error) {
	saved := wanted
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO user_preferences (user_id, kind, word, value) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, kind, word) DO UPDATE SET value = excluded.value, remembered_at = now()
			RETURNING preference_id, remembered_at, coalesce((SELECT product_name FROM products WHERE product_id = (value->>'product_id')::integer), '')`,
			userID, wanted.Kind, wanted.Word, wanted.Value).Scan(&saved.ID, &saved.RememberedAt, &saved.ProductName); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM user_preferences WHERE preference_id IN (
			SELECT preference_id FROM user_preferences WHERE user_id = $1 AND kind <> $2
			ORDER BY remembered_at DESC, preference_id DESC OFFSET $3)`, userID, preference.Compare, preference.MaxAnswers)
		return err
	})
	if err != nil {
		return preference.Preference{}, fmt.Errorf("設定を覚えられません: %w", err)
	}
	return saved, nil
}

// SetCompare は、userID の人の比べ方を覚える。空なら、比べない（初めの設定）に戻す。
func (p *Preferences) SetCompare(ctx context.Context, userID int, compare analytics.Comparison) error {
	if compare != "" {
		_, err := p.Remember(ctx, userID, preference.Preference{Kind: preference.Compare, Value: preference.Value{Compare: compare}})
		return err
	}
	if _, err := p.pool.Exec(ctx, "DELETE FROM user_preferences WHERE user_id = $1 AND kind = $2", userID, preference.Compare); err != nil {
		return fmt.Errorf("比べ方を消せません: %w", err)
	}
	return nil
}

// Forget は、userID の人の、番号が id の設定を消す。なければ（ほかの人のものでも）false。
func (p *Preferences) Forget(ctx context.Context, userID int, id int64) (bool, error) {
	tag, err := p.pool.Exec(ctx, "DELETE FROM user_preferences WHERE user_id = $1 AND preference_id = $2", userID, id)
	if err != nil {
		return false, fmt.Errorf("覚えている設定を消せません: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ForgetAnswers は、userID の人の、聞き返しへの答えを全部消す。比べ方は残す。
func (p *Preferences) ForgetAnswers(ctx context.Context, userID int) error {
	if _, err := p.pool.Exec(ctx, "DELETE FROM user_preferences WHERE user_id = $1 AND kind <> $2", userID, preference.Compare); err != nil {
		return fmt.Errorf("覚えている設定を消せません: %w", err)
	}
	return nil
}

// Reset は、email の人の設定を、比べ方も含めて全部消す。公開しているテストアカウントを元に戻すときに使う。
func (p *Preferences) Reset(ctx context.Context, email string) error {
	if _, err := p.pool.Exec(ctx, `DELETE FROM user_preferences WHERE user_id IN (SELECT user_id FROM users WHERE email = $1)`, strings.ToLower(email)); err != nil {
		return fmt.Errorf("覚えている設定を消せません: %w", err)
	}
	return nil
}
