package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/domain/access"
)

// StoreSpend は、店舗の 1 か月の客数と客単価。
type StoreSpend struct {
	StoreID     int
	StoreName   string
	Customers   int64
	SalesAmount int64    // 円
	AvgSpend    *float64 // 売上額 ÷ 客数。客がいなければ nil
}

// SpendReport は、ある月の客単価。
type SpendReport struct {
	Month time.Time
	Rows  []StoreSpend
}

// Spend は、month の月の客数と客単価を、店舗ごとに返す（D-08）。month が nil なら、データの最終日の月。
func (s *Sales) Spend(ctx context.Context, month *time.Time) (SpendReport, error) {
	report := SpendReport{}
	var err error
	if report.Month, err = s.monthOrLatest(ctx, month); err != nil {
		return SpendReport{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT store_id::int, store_name, customers::bigint, sales_amount::bigint, avg_spend::float8
		FROM v_customers_store_month WHERE year_month = $1 AND ($2::int IS NULL OR store_id = $2)
		ORDER BY store_id`, report.Month, access.StoreID(ctx))
	if err != nil {
		return SpendReport{}, fmt.Errorf("客単価を集計できません: %w", err)
	}
	if report.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[StoreSpend]); err != nil {
		return SpendReport{}, fmt.Errorf("客単価の集計を読めません: %w", err)
	}
	return report, nil
}

// RegionRepeat は、地域の 1 か月のリピート率。
type RegionRepeat struct {
	RegionID        int
	RegionName      string
	VisitingMembers int      // その月にその地域の店に来た会員
	RepeatMembers   int      // そのうち 2 回以上来た会員
	Rate            *float64 // RepeatMembers ÷ VisitingMembers
}

// RepeatReport は、ある月のリピート率。
type RepeatReport struct {
	Month time.Time
	Rows  []RegionRepeat
}

// Repeat は、month の月のリピート率を、地域ごとに返す（D-08）。month が nil なら、データの最終日の月。
func (s *Sales) Repeat(ctx context.Context, month *time.Time) (RepeatReport, error) {
	// 地域の値は、ほかの店舗の客も数えるので、店長には出さない
	if _, limited := access.Limited(ctx); limited {
		return RepeatReport{}, access.ErrForbidden
	}
	report := RepeatReport{}
	var err error
	if report.Month, err = s.monthOrLatest(ctx, month); err != nil {
		return RepeatReport{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT region_id::int, region_name, visiting_members::int, repeat_members::int, repeat_rate::float8
		FROM v_repeat_region_month WHERE year_month = $1 ORDER BY region_id`, report.Month)
	if err != nil {
		return RepeatReport{}, fmt.Errorf("リピート率を集計できません: %w", err)
	}
	if report.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RegionRepeat]); err != nil {
		return RepeatReport{}, fmt.Errorf("リピート率の集計を読めません: %w", err)
	}
	return report, nil
}
