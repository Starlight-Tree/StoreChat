package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"storechat/internal/usage"
)

// 調べた質問の採用（docs/adr/0075-adopted-queries.md）。採用した質問は、質問の記録が消えても残るように、別の表に写す。

// maxListed は、一覧に出す、まだ見ていない・使わない質問の数。採用した質問は、全部出す
const maxListed = 100

// 調べて答えた質問の行。削除した会話の質問は、文が空なので当てはまらない
const exploredRow = `explored_at IS NOT NULL AND outcome = 'answered' AND question <> '' AND reply -> 'result' ->> 'kind' = 'exploration'`

// 質問の記録のうち、採用していないもの
const unadopted = `SELECT log_id, question, explored_at, reply, CASE WHEN rejected_at IS NULL THEN 'pending' ELSE 'rejected' END
	FROM question_logs q WHERE ` + exploredRow + ` AND NOT EXISTS (SELECT 1 FROM adopted_queries a WHERE a.answer_id = q.log_id)`

const adoptedRows = `SELECT answer_id, question, explored_at, jsonb_build_object('result', result), 'adopted' FROM adopted_queries`

// Explorations は、調べて答えた質問を、新しい順に返す。確かめ済みの答えは、もう採用した SQL なので返さない。
func (l *Ledger) Explorations(ctx context.Context) ([]usage.Exploration, error) {
	rows, err := l.pool.Query(ctx, `SELECT * FROM ((`+unadopted+` AND NOT reply -> 'result' ? 'verified_question'
		ORDER BY explored_at DESC, log_id DESC LIMIT $1) UNION ALL (`+adoptedRows+`)) AS listed (id, question, explored_at, reply, review)
		ORDER BY explored_at DESC, id DESC`, maxListed)
	if err != nil {
		return nil, fmt.Errorf("調べた質問を読めません: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[usage.Exploration])
	if err != nil {
		return nil, fmt.Errorf("調べた質問を読めません: %w", err)
	}
	return found, nil
}

// Exploration は、番号が id の、調べて答えた質問を返す。なければ usage.ErrNoQuestion。
func (l *Ledger) Exploration(ctx context.Context, id int64) (usage.Exploration, error) {
	rows, err := l.pool.Query(ctx, unadopted+" AND log_id = $1 UNION ALL "+adoptedRows+" WHERE answer_id = $1", id)
	if err != nil {
		return usage.Exploration{}, fmt.Errorf("調べた質問を読めません: %w", err)
	}
	found, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[usage.Exploration])
	if errors.Is(err, pgx.ErrNoRows) {
		return usage.Exploration{}, usage.ErrNoQuestion
	}
	if err != nil {
		return usage.Exploration{}, fmt.Errorf("調べた質問を読めません: %w", err)
	}
	return found, nil
}

// Adopt は、id の質問を、期間を入れ替えられる SQL と一緒に採用する。reviewer は採用した人。もう採用していれば、何も変えない。
// 調べて答えた質問がなければ usage.ErrNoQuestion、usage.MaxAdopted 件あれば usage.ErrTooManyAdopted。
func (l *Ledger) Adopt(ctx context.Context, id int64, sql string, reviewer int) error {
	return l.review(ctx, "採用できません", func(tx pgx.Tx) error {
		// 同時に採用しても、上限を超えないように、順番に通す
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('storechat.adoption'))"); err != nil {
			return err
		}
		var adopted, others int
		err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE answer_id = $1), count(*) FILTER (WHERE answer_id <> $1) FROM adopted_queries", id).Scan(&adopted, &others)
		if err != nil || adopted > 0 {
			return err
		}
		if others >= usage.MaxAdopted {
			return usage.ErrTooManyAdopted
		}
		tag, err := tx.Exec(ctx, `INSERT INTO adopted_queries (answer_id, question, sql, result, explored_at, adopted_by)
			SELECT log_id, question, $2, reply -> 'result', explored_at, $3 FROM question_logs WHERE log_id = $1 AND `+exploredRow, id, sql, reviewer)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return usage.ErrNoQuestion
		}
		_, err = tx.Exec(ctx, "UPDATE question_logs SET rejected_at = NULL WHERE log_id = $1", id)
		return err
	})
}

// Reject は、id の質問を「使わない」にする。採用していれば、取り消す。なければ usage.ErrNoQuestion。
func (l *Ledger) Reject(ctx context.Context, id int64) error {
	return l.withdraw(ctx, id, "UPDATE question_logs SET rejected_at = now() WHERE log_id = $1 AND "+exploredRow)
}

// Reopen は、id の質問を、まだ見ていないことに戻す。採用も「使わない」も取り消す。なければ usage.ErrNoQuestion。
func (l *Ledger) Reopen(ctx context.Context, id int64) error {
	return l.withdraw(ctx, id, "UPDATE question_logs SET rejected_at = NULL WHERE log_id = $1 AND "+exploredRow)
}

// withdraw は、id の採用を取り消し、質問の記録があれば mark で印を変える。記録がもう消えていても、採用を取り消せば足りる。
func (l *Ledger) withdraw(ctx context.Context, id int64, mark string) error {
	return l.review(ctx, "調べた質問の印を変えられません", func(tx pgx.Tx) error {
		removed, err := tx.Exec(ctx, "DELETE FROM adopted_queries WHERE answer_id = $1", id)
		if err != nil {
			return err
		}
		marked, err := tx.Exec(ctx, mark, id)
		if err != nil {
			return err
		}
		if removed.RowsAffected()+marked.RowsAffected() == 0 {
			return usage.ErrNoQuestion
		}
		return nil
	})
}

// review は、change を 1 つの取引で行う。決まった失敗はそのまま、ほかの失敗は problem を付けて返す。
func (l *Ledger) review(ctx context.Context, problem string, change func(tx pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, l.pool, change)
	if err == nil || errors.Is(err, usage.ErrNoQuestion) || errors.Is(err, usage.ErrTooManyAdopted) {
		return err
	}
	return fmt.Errorf("%s: %w", problem, err)
}

// Adopted は、採用した質問と SQL を、採用した順に返す。
func (l *Ledger) Adopted(ctx context.Context) ([]usage.AdoptedQuery, error) {
	rows, err := l.pool.Query(ctx, "SELECT answer_id, question, sql FROM adopted_queries ORDER BY adopted_at, answer_id")
	if err != nil {
		return nil, fmt.Errorf("採用した SQL を読めません: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[usage.AdoptedQuery])
	if err != nil {
		return nil, fmt.Errorf("採用した SQL を読めません: %w", err)
	}
	return found, nil
}
