// Package postgres は、質問の記録と、利用の上限の確認を、PostgreSQL で行う（docs/adr/0009-usage-limits.md）。
// 上限・費用の規則と、会話の履歴の型は、親の usage にある。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/usage"
)

// 1 日は、日本時間の 0 時で変わる
var japan = time.FixedZone("JST", 9*60*60)

// 呼んでいる最中の質問は、費用がまだ分からないので、1 問で使いうる最大のこの値で数える（docs/adr/0009-usage-limits.md）
const reservedYen = 20

// 呼び出しが失敗して使った量が分からないときは、この値で数える（手元の実測で、99% の問は 3 円以下）
const failedYen = 3

// 上限で断った記録は、1 人 1 日この件数まで（それより先は、記録せずに断る）
const maxRefusalRecords = 10

// 質問の記録を残す日数。これより前の行は消す（docs/adr/0026-question-log-retention.md）
const retentionDays = 90

// deletedRetentionDays は、利用者が削除した会話の行を残す日数（docs/adr/0048-delete-conversation.md）
const deletedRetentionDays = 30

// 消す処理を流す間隔。質問を記録するとき、前に流してからこれだけたっていれば流す
const purgeEvery = 24 * time.Hour

// Ledger は、質問を question_logs に記録し、上限を確かめる。
type Ledger struct {
	pool          *pgxpool.Pool
	limits        usage.Limits
	guidePerDay   int // ガイドの答えの 1 人 1 日の回数の上限
	guideOverall  int // ガイドの答えの全員の合計の 1 日の回数の上限
	explorePerDay int // 調べる回数の全員の合計の 1 日の上限
	now           func() time.Time

	purgeMu  sync.Mutex
	purgedAt time.Time // 前に消す処理を流した時刻。流していなければゼロ
}

// NewLedger は、limits の上限で記録する。now は、今の時刻を返す関数。
// ガイドの回数の上限は、1 人が DefaultGuideAnswersPerDay、全員の合計が DefaultGuideAnswersOverallPerDay。調べる回数の上限は、DefaultExplorationsPerDay。
func NewLedger(pool *pgxpool.Pool, limits usage.Limits, now func() time.Time) *Ledger {
	return &Ledger{pool: pool, limits: limits, guidePerDay: usage.DefaultGuideAnswersPerDay,
		guideOverall: usage.DefaultGuideAnswersOverallPerDay, explorePerDay: usage.DefaultExplorationsPerDay, now: now}
}

// WithGuideOverallLimit は、ガイドの答えの全員の合計の 1 日の回数の上限を perDay にして、l を返す。0 なら、ガイドは使えない。
func (l *Ledger) WithGuideOverallLimit(perDay int) *Ledger {
	l.guideOverall = perDay
	return l
}

// WithGuideLimit は、ガイドの答えの 1 人 1 日の回数の上限を perDay にして、l を返す。0 なら、ガイドは使えない。
func (l *Ledger) WithGuideLimit(perDay int) *Ledger {
	l.guidePerDay = perDay
	return l
}

// dayRange は、now の日（日本時間の 0 時から翌日の 0 時の前まで）の範囲を返す。
func dayRange(now time.Time) (from, to time.Time) {
	today := now.In(japan)
	from = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, japan)
	return from, from.AddDate(0, 0, 1)
}

// Purge は、retentionDays 日より前の質問の記録と、削除した会話の行（質問の文が空）のうち deletedRetentionDays 日より前の行を消して、
// 消した行の数を返す。
// そのあと、Google で入った本部のユーザーのうち、最後のログインが retentionDays 日より前で、質問の記録が残っていない行も消す
// （店長とテストアカウントは消さない。docs/adr/0030-open-google-login.md）。ユーザーの行の数は、返す数に入れない。
func (l *Ledger) Purge(ctx context.Context) (int64, error) {
	cutoff := l.now().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	deletedCutoff := l.now().Add(-time.Duration(deletedRetentionDays) * 24 * time.Hour)
	tag, err := l.pool.Exec(ctx, "DELETE FROM question_logs WHERE asked_at < $1 OR (question = '' AND asked_at < $2)", cutoff, deletedCutoff)
	if err != nil {
		return 0, fmt.Errorf("古い質問の記録を消せません: %w", err)
	}
	if _, err := l.pool.Exec(ctx, `DELETE FROM users u
		WHERE u.sign_in = 'google' AND u.role = 'hq' AND u.last_login_at < $1
		AND NOT EXISTS (SELECT 1 FROM question_logs q WHERE q.user_id = u.user_id)`, cutoff); err != nil {
		return 0, fmt.Errorf("使われなくなったユーザーを消せません: %w", err)
	}
	return tag.RowsAffected(), nil
}

// purgeIfDue は、前に流してから purgeEvery 以上たっていれば、古い記録を消す。
// 失敗しても、質問の記録は止めない（ログに残すだけ。次に流すのは 1 日後）。
func (l *Ledger) purgeIfDue(ctx context.Context) {
	l.purgeMu.Lock()
	now := l.now()
	due := l.purgedAt.IsZero() || now.Sub(l.purgedAt) >= purgeEvery
	if due {
		l.purgedAt = now
	}
	l.purgeMu.Unlock()
	if !due {
		return
	}
	if _, err := l.Purge(ctx); err != nil {
		slog.ErrorContext(ctx, "古い記録を消せません", "error", err)
	}
}

// Begin は、質問を記録して、その番号を返す。上限に達していれば、断りとして記録して（1 人 1 日 10 件まで）ErrLimitReached を返す。
// 呼んだあとは、Finish で結果を書き足す。それまでの区分は error。
func (l *Ledger) Begin(ctx context.Context, userID int, question string) (int64, error) {
	l.purgeIfDue(ctx)
	now := l.now()
	from, to := dayRange(now)

	var id int64
	reached := false
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		// 同時に届いた質問が、同じ残りを数えないように、順番に通す
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('storechat.usage'))"); err != nil {
			return err
		}
		var asked, refused int
		var spent float64
		err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE user_id = $1 AND outcome <> 'refused_limit' AND via = 'chat'),
				count(*) FILTER (WHERE user_id = $1 AND outcome = 'refused_limit'),
				coalesce(sum(cost_yen), 0)::float8
			FROM question_logs WHERE asked_at >= $2 AND asked_at < $3`, userID, from, to).Scan(&asked, &refused, &spent)
		if err != nil {
			return err
		}
		outcome, cost := "error", float64(reservedYen)
		if asked >= l.limits.QuestionsPerDay || spent >= l.limits.YenPerDay {
			reached = true
			if refused >= maxRefusalRecords {
				return nil // 記録せずに断る（番号は 0）
			}
			outcome, cost = "refused_limit", 0
		}
		return tx.QueryRow(ctx, `INSERT INTO question_logs (user_id, asked_at, question, outcome, cost_yen)
			VALUES ($1, $2, $3, $4, $5) RETURNING log_id`, userID, now, question, outcome, cost).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("質問を記録できません: %w", err)
	}
	if reached {
		return id, usage.ErrLimitReached
	}
	return id, nil
}

// queryer は、プールと、トランザクションの両方が持つ、1 行を読む操作。
type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// countGuide は、from から to までのガイドの記録の数を、userID の分と、全員の分で返す。
// A3 のレポート（via が report）も、紙を作るたびに 1 回と数える（docs/adr/0059-a3-report.md）。
func countGuide(ctx context.Context, q queryer, userID int, from, to time.Time) (mine, overall int, err error) {
	err = q.QueryRow(ctx, `SELECT count(*) FILTER (WHERE user_id = $1), count(*) FROM question_logs
		WHERE via IN ('guide', 'report') AND asked_at >= $2 AND asked_at < $3`, userID, from, to).Scan(&mine, &overall)
	return mine, overall, err
}

// guideLimitReached は、1 人の上限か、全員の合計の上限に達しているかを返す。
func (l *Ledger) guideLimitReached(mine, overall int) bool {
	return mine >= l.guidePerDay || overall >= l.guideOverall
}

// CheckGuide は、今日のガイドの答えが、userID の上限か、全員の合計の上限に達していれば、ErrLimitReached を返す。数えるだけで、記録しない。
// 集計の前に呼んで、上限のときは集計しない（docs/adr/0028-guide-daily-limit.md、docs/adr/0030-open-google-login.md）。
func (l *Ledger) CheckGuide(ctx context.Context, userID int) error {
	from, to := dayRange(l.now())
	mine, overall, err := countGuide(ctx, l.pool, userID, from, to)
	if err != nil {
		return fmt.Errorf("ガイドの回数を数えられません: %w", err)
	}
	if l.guideLimitReached(mine, overall) {
		return usage.ErrLimitReached
	}
	return nil
}

// RecordGuide は、ガイドの答えを質問ログに残して、その番号を返す。AI は呼ばず、費用もかからない。
// 文章の質問の利用上限には数えない（回数を数えるのは、via が chat の行だけ）。
// 1 人の上限か、全員の合計の上限に達していれば、記録せずに、ErrLimitReached と番号 0 を返す（docs/adr/0028-guide-daily-limit.md、docs/adr/0030-open-google-login.md）。
func (l *Ledger) RecordGuide(ctx context.Context, userID int, question, outcome string) (int64, error) {
	return l.recordGuideUse(ctx, userID, question, outcome, "guide")
}

// RecordReport は、A3 のレポートを作ったことを質問ログに残して、その番号を返す（docs/adr/0059-a3-report.md）。
// 費用とトークンは 0。会話の番号は付けないので、会話の履歴と「どう計算した？」には出ない。
// ガイドの回数に 1 回と数え、上限に達していれば、記録せずに ErrLimitReached と番号 0 を返す。
func (l *Ledger) RecordReport(ctx context.Context, userID int, title string) (int64, error) {
	return l.recordGuideUse(ctx, userID, title, "answered", "report")
}

// recordGuideUse は、ガイドの回数に数える行（via が guide か report）を残す。
func (l *Ledger) recordGuideUse(ctx context.Context, userID int, question, outcome, via string) (int64, error) {
	l.purgeIfDue(ctx)
	now := l.now()
	from, to := dayRange(now)

	var id int64
	reached := false
	err := pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		// 同時に届いた答えが、同じ残りを数えないように、順番に通す
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('storechat.usage'))"); err != nil {
			return err
		}
		mine, overall, err := countGuide(ctx, tx, userID, from, to)
		if err != nil {
			return err
		}
		if l.guideLimitReached(mine, overall) {
			reached = true
			return nil
		}
		return tx.QueryRow(ctx, `INSERT INTO question_logs (user_id, asked_at, question, outcome, via)
			VALUES ($1, $2, $3, $4, $5) RETURNING log_id`, userID, now, question, outcome, via).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("ガイドの回数に数える記録を残せません: %w", err)
	}
	if reached {
		return 0, usage.ErrLimitReached
	}
	return id, nil
}

// Remember は、id の質問に、会話の番号と、結果の計算の条件（JSON）を書き足す。条件がなければ basis は nil。
// 削除した質問（質問の文が空）には、何も書き足さない（docs/adr/0048-delete-conversation.md。このあとの書き足しも同じ）。
func (l *Ledger) Remember(ctx context.Context, id int64, conversation string, basis []byte) error {
	_, err := l.pool.Exec(ctx, "UPDATE question_logs SET conversation_id = $2, basis = $3 WHERE log_id = $1 AND question <> ''",
		id, conversation, basis)
	if err != nil {
		return fmt.Errorf("会話を記録できません: %w", err)
	}
	return nil
}

// RememberDecision は、id の質問に、AI が選んだ集計（JSON）を書き足す（docs/adr/0027-follow-up-context.md）。
func (l *Ledger) RememberDecision(ctx context.Context, id int64, decision []byte) error {
	if _, err := l.pool.Exec(ctx, "UPDATE question_logs SET decision = $2 WHERE log_id = $1 AND question <> ''", id, decision); err != nil {
		return fmt.Errorf("AI が選んだ集計を残せません: %w", err)
	}
	return nil
}

// RecallDecision は、userID の conversation の会話の、いちばん新しい質問の文と、AI が選んだ集計を返す。
// 案内（guided）の行は飛ばす。「ありがとう」のあとの「先月は？」が通じるように（docs/adr/0037-guided-replies.md）。
// 答えていない行（回答を待っている・答えられなかった・上限で断った）も飛ばす。
// いちばん新しい質問に集計がなければ（断り・ガイドなど）、decision は nil。会話がなければ、どちらも空。
// ほかの人の記録は、会話の番号が同じでも読まない。
func (l *Ledger) RecallDecision(ctx context.Context, userID int, conversation string) (string, []byte, error) {
	var question string
	var decision []byte
	err := l.pool.QueryRow(ctx, `SELECT question, decision FROM question_logs
		WHERE user_id = $1 AND conversation_id = $2 AND outcome NOT IN ('guided', 'error', 'refused_limit')
		ORDER BY log_id DESC LIMIT 1`, userID, conversation).Scan(&question, &decision)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("直前の集計を読めません: %w", err)
	}
	return question, decision, nil
}

// Recall は、userID の conversation の会話で、いちばん新しい条件を返す。なければ nil。
// ほかの人の記録は、会話の番号が同じでも読まない。
func (l *Ledger) Recall(ctx context.Context, userID int, conversation string) ([]byte, error) {
	var basis []byte
	err := l.pool.QueryRow(ctx, `SELECT basis FROM question_logs
		WHERE user_id = $1 AND conversation_id = $2 AND basis IS NOT NULL
		ORDER BY log_id DESC LIMIT 1`, userID, conversation).Scan(&basis)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("会話を読めません: %w", err)
	}
	return basis, nil
}

// Finish は、質問の結果と、使ったトークンと費用を書き足す。
// 使った量が分からないとき（tokens.Unknown）は、費用を failedYen にする。
func (l *Ledger) Finish(ctx context.Context, id int64, outcome string, tokens usage.Tokens) error {
	query := "UPDATE question_logs SET outcome = $2, tokens = $3, cost_yen = $4 WHERE log_id = $1"
	args := []any{id, outcome, tokens.Input + tokens.Output, usage.CostYen(tokens)}
	if tokens.Unknown {
		query, args = "UPDATE question_logs SET outcome = $2, cost_yen = $3 WHERE log_id = $1", []any{id, outcome, failedYen}
	}
	if _, err := l.pool.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("質問の結果を記録できません: %w", err)
	}
	return nil
}
