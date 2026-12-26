package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"storechat/internal/usage"
)

// 用意した集計で答えられない質問を調べる回数と、その記録（docs/adr/0072-bigquery-fallback.md）。

// WithExploreLimit は、調べる回数の全員の合計の 1 日の上限を perDay にして、l を返す。0 なら、調べられない。
func (l *Ledger) WithExploreLimit(perDay int) *Ledger {
	l.explorePerDay = perDay
	return l
}

// OfferExploration は、id の断った質問に、調べられる印を付ける。
func (l *Ledger) OfferExploration(ctx context.Context, id int64) error {
	if _, err := l.pool.Exec(ctx, "UPDATE question_logs SET explorable = true WHERE log_id = $1 AND question <> ''", id); err != nil {
		return fmt.Errorf("調べられる印を付けられません: %w", err)
	}
	return nil
}

// BeginExploration は、userID の conversation の、印の付いた質問 id を調べ始めたことを残し、質問の文を返す。
// 印の無い質問・ほかの人の質問・もう調べた質問は usage.ErrNoQuestion。
// 今日の回数が上限に達していれば、調べたことにせずに usage.ErrLimitReached。
func (l *Ledger) BeginExploration(ctx context.Context, userID int, conversation string, id int64) (string, error) {
	now := l.now()
	from, to := dayRange(now)
	var question string
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		// 同時に届いた求めが、同じ残りを数えないように、順番に通す
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('storechat.usage'))"); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT question FROM question_logs
			WHERE log_id = $1 AND user_id = $2 AND conversation_id = $3 AND explorable AND explored_at IS NULL AND question <> ''`,
			id, userID, conversation).Scan(&question)
		if errors.Is(err, pgx.ErrNoRows) {
			return usage.ErrNoQuestion
		}
		if err != nil {
			return err
		}
		var explored int
		err = tx.QueryRow(ctx, "SELECT count(*) FROM question_logs WHERE explored_at >= $1 AND explored_at < $2", from, to).Scan(&explored)
		if err != nil {
			return err
		}
		if explored >= l.explorePerDay {
			return usage.ErrLimitReached
		}
		_, err = tx.Exec(ctx, "UPDATE question_logs SET explored_at = $2 WHERE log_id = $1", id, now)
		return err
	})
	if errors.Is(err, usage.ErrNoQuestion) || errors.Is(err, usage.ErrLimitReached) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("調べる質問を記録できません: %w", err)
	}
	return question, nil
}

// FinishExploration は、id の質問の区分を断りから答えに変え、結果の計算の条件（JSON）を書き足す。
func (l *Ledger) FinishExploration(ctx context.Context, id int64, basis []byte) error {
	_, err := l.pool.Exec(ctx, "UPDATE question_logs SET outcome = 'answered', basis = $2 WHERE log_id = $1 AND question <> ''", id, basis)
	if err != nil {
		return fmt.Errorf("調べた結果を記録できません: %w", err)
	}
	return nil
}
