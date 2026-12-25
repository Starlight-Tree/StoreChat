package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"storechat/internal/usage"
)

// 会話の履歴（docs/adr/0015-conversation-history.md）。返した答えを質問ログに残し、本人にだけ返す。

// 一覧に出す会話の数
const shownConversations = 30

// SaveSteps は、id の質問に、ガイドで会話に出した質問の文と選んだものの組（JSON）を書き足す。
func (l *Ledger) SaveSteps(ctx context.Context, id int64, steps []byte) error {
	if _, err := l.pool.Exec(ctx, "UPDATE question_logs SET steps = $2 WHERE log_id = $1 AND question <> ''", id, steps); err != nil {
		return fmt.Errorf("ガイドの質問と答えを残せません: %w", err)
	}
	return nil
}

// SaveReply は、id の質問に、返した答えを書き足す。
func (l *Ledger) SaveReply(ctx context.Context, id int64, reply []byte) error {
	if _, err := l.pool.Exec(ctx, "UPDATE question_logs SET reply = $2 WHERE log_id = $1 AND question <> ''", id, reply); err != nil {
		return fmt.Errorf("答えを残せません: %w", err)
	}
	return nil
}

// Conversations は、userID の会話を、新しい順に返す。
func (l *Ledger) Conversations(ctx context.Context, userID int) ([]usage.ConversationSummary, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT conversation_id::text, (array_agg(question ORDER BY log_id))[1], max(asked_at)
		FROM question_logs
		WHERE user_id = $1 AND conversation_id IS NOT NULL AND reply IS NOT NULL
		GROUP BY conversation_id
		ORDER BY max(log_id) DESC LIMIT $2`, userID, shownConversations)
	if err != nil {
		return nil, fmt.Errorf("会話の一覧を読めません: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[usage.ConversationSummary])
	if err != nil {
		return nil, fmt.Errorf("会話の一覧を読めません: %w", err)
	}
	return found, nil
}

// Conversation は、userID の会話の質問と答えを、聞いた順に返す。ほかの人の会話は、番号が合っていても返さない。
func (l *Ledger) Conversation(ctx context.Context, userID int, conversation string) ([]usage.Exchange, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT question, asked_at, reply, steps FROM question_logs
		WHERE user_id = $1 AND conversation_id = $2 AND reply IS NOT NULL
		ORDER BY log_id`, userID, conversation)
	if err != nil {
		return nil, fmt.Errorf("会話を読めません: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[usage.Exchange])
	if err != nil {
		return nil, fmt.Errorf("会話を読めません: %w", err)
	}
	return found, nil
}

// Answer は、userID の会話で、結果のある答えを古い順に数えた n 番目（1 から）を、本人の表示名と一緒に返す（docs/adr/0059-a3-report.md）。
// ほかの人の会話と、ない番号は usage.ErrNoAnswer。
func (l *Ledger) Answer(ctx context.Context, userID int, conversation string, n int) (usage.Answer, error) {
	if n < 1 {
		return usage.Answer{}, usage.ErrNoAnswer
	}
	return l.answer(ctx, "ORDER BY q.log_id OFFSET $3 LIMIT 1", userID, conversation, n-1)
}

// AnswerByID は、userID の会話の、質問の記録の番号が id の、結果のある答えを返す。ほかの人の会話と、ない番号は usage.ErrNoAnswer。
func (l *Ledger) AnswerByID(ctx context.Context, userID int, conversation string, id int64) (usage.Answer, error) {
	return l.answer(ctx, "AND q.log_id = $3", userID, conversation, id)
}

// answer は、userID の会話の、結果のある答えから、pick で選んだ 1 つを返す。pick は、この上の決まった SQL だけで、利用者の入力は入らない。
func (l *Ledger) answer(ctx context.Context, pick string, args ...any) (usage.Answer, error) {
	var answer usage.Answer
	err := l.pool.QueryRow(ctx, `
		SELECT q.question, q.asked_at, q.reply, u.display_name FROM question_logs q JOIN users u USING (user_id)
		WHERE q.user_id = $1 AND q.conversation_id = $2 AND jsonb_typeof(q.reply -> 'result') = 'object' `+pick, args...).Scan(&answer.Question, &answer.AskedAt, &answer.Reply, &answer.Author)
	if errors.Is(err, pgx.ErrNoRows) {
		return usage.Answer{}, usage.ErrNoAnswer
	}
	if err != nil {
		return usage.Answer{}, fmt.Errorf("会話の答えを読めません: %w", err)
	}
	return answer, nil
}

// DeleteConversation は、userID の会話の質問と答えを消す。日時と費用の行は、利用上限のために残し、あとで Purge が消す
// （docs/adr/0048-delete-conversation.md）。その人の会話がなければ false。
func (l *Ledger) DeleteConversation(ctx context.Context, userID int, conversation string) (bool, error) {
	tag, err := l.pool.Exec(ctx, `
		UPDATE question_logs SET question = '', reply = NULL, steps = NULL, basis = NULL, decision = NULL, conversation_id = NULL
		WHERE user_id = $1 AND conversation_id = $2`, userID, conversation)
	if err != nil {
		return false, fmt.Errorf("会話を削除できません: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
