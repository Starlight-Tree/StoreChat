package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"storechat/internal/usage"
)

// Totals は、今日の値と上限、直近 usage.TotalsDays 日の日ごとの合計を返す（docs/adr/0051-role-pages.md）。
// 読むのは、全員の合計だけ。人ごとの値・メールアドレス・質問の文は読まない。記録のない日は 0。
func (l *Ledger) Totals(ctx context.Context) (usage.Totals, error) {
	today, tomorrow := dayRange(l.now())
	first := today.AddDate(0, 0, -(usage.TotalsDays - 1))
	days := make([]usage.Day, usage.TotalsDays)
	for i := range days {
		days[i].Date = first.AddDate(0, 0, i)
	}

	rows, err := l.pool.Query(ctx, `
		SELECT ((asked_at AT TIME ZONE 'Asia/Tokyo')::date - ($1::timestamptz AT TIME ZONE 'Asia/Tokyo')::date)::int,
		       count(DISTINCT user_id)::int,
		       (count(*) FILTER (WHERE via = 'chat' AND outcome = 'answered'))::int,
		       (count(*) FILTER (WHERE via = 'chat' AND outcome IN ('clarify', 'guided')))::int,
		       (count(*) FILTER (WHERE via = 'chat' AND starts_with(outcome, 'refused_')))::int,
		       (count(*) FILTER (WHERE via = 'chat' AND outcome = 'error'))::int,
		       (count(*) FILTER (WHERE via IN ('guide', 'report')))::int, -- A3 のレポートも、ガイドの回数に数える（ADR-0059）
		       coalesce(sum(cost_yen), 0)::float8
		FROM question_logs WHERE asked_at >= $1 AND asked_at < $2
		GROUP BY 1`, first, tomorrow)
	if err != nil {
		return usage.Totals{}, fmt.Errorf("利用の合計を読めません: %w", err)
	}
	var index int
	var day usage.Day
	_, err = pgx.ForEachRow(rows, []any{&index, &day.Users, &day.Answered, &day.Clarified, &day.Refused, &day.Failed,
		&day.GuideAnswers, &day.CostYen}, func() error {
		if index >= 0 && index < len(days) {
			day.Date = days[index].Date
			days[index] = day
		}
		return nil
	})
	if err != nil {
		return usage.Totals{}, fmt.Errorf("利用の合計を読めません: %w", err)
	}

	last := days[len(days)-1]
	return usage.Totals{
		Today: usage.Today{CostYen: last.CostYen, CostLimitYen: l.limits.YenPerDay,
			GuideAnswers: last.GuideAnswers, GuideLimit: l.guideOverall},
		Days: days,
	}, nil
}
