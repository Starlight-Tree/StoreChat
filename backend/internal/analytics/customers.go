package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/domain/access"
	"storechat/internal/domain/analytics"
)

// Spend は、month の月の客数と客単価を、店舗ごとに返す（D-08）。month が nil なら、データの最終日の月。
func (s *Sales) Spend(ctx context.Context, month *time.Time) (analytics.SpendReport, error) {
	report := analytics.SpendReport{}
	var err error
	if report.Month, err = s.monthOrLatest(ctx, month); err != nil {
		return analytics.SpendReport{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT store_id::int, store_name, customers::bigint, sales_amount::bigint, avg_spend::float8
		FROM v_customers_store_month WHERE year_month = $1 AND ($2::int IS NULL OR store_id = $2)
		ORDER BY store_id`, report.Month, access.StoreID(ctx))
	if err != nil {
		return analytics.SpendReport{}, fmt.Errorf("客単価を集計できません: %w", err)
	}
	if report.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.StoreSpend]); err != nil {
		return analytics.SpendReport{}, fmt.Errorf("客単価の集計を読めません: %w", err)
	}
	return report, nil
}

// Repeat は、month の月のリピート率を、地域ごとに返す（D-08）。month が nil なら、データの最終日の月。
func (s *Sales) Repeat(ctx context.Context, month *time.Time) (analytics.RepeatReport, error) {
	// 地域の値は、ほかの店舗の客も数えるので、店長には出さない
	if _, limited := access.Limited(ctx); limited {
		return analytics.RepeatReport{}, access.ErrForbidden
	}
	report := analytics.RepeatReport{}
	var err error
	if report.Month, err = s.monthOrLatest(ctx, month); err != nil {
		return analytics.RepeatReport{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT region_id::int, region_name, visiting_members::int, repeat_members::int, repeat_rate::float8
		FROM v_repeat_region_month WHERE year_month = $1 ORDER BY region_id`, report.Month)
	if err != nil {
		return analytics.RepeatReport{}, fmt.Errorf("リピート率を集計できません: %w", err)
	}
	if report.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.RegionRepeat]); err != nil {
		return analytics.RepeatReport{}, fmt.Errorf("リピート率の集計を読めません: %w", err)
	}
	return report, nil
}
