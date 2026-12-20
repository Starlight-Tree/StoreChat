package postgres

import (
	"context"
	"fmt"
	"time"

	"storechat/internal/warehouse"
)

var _ warehouse.Spanner = (*Source)(nil)

// Span は、表のデータがある最初の月と最後の月を返す。データが 1 行もないときは、found が false。
func (s *Source) Span(ctx context.Context, table warehouse.Table) (first, last warehouse.Month, found bool, err error) {
	to, ok := targets[table.Name]
	if !ok || to.date == "" {
		return first, last, false, fmt.Errorf("期間を調べられない表です: %q", table.Name)
	}
	// 表名と列名は、コードの中の表（targets）から入れる。利用者の入力は入らない。
	query := fmt.Sprintf("SELECT min(%[1]s), max(%[1]s) FROM %[2]s", to.date, qualified(table, s.bySystem))
	var firstDay, lastDay *time.Time // 行がないとき、min・max は NULL
	if err := s.pool.QueryRow(ctx, query).Scan(&firstDay, &lastDay); err != nil {
		return first, last, false, err
	}
	if firstDay == nil || lastDay == nil {
		return first, last, false, nil
	}
	const monthLayout = "2006-01"
	if first, err = warehouse.ParseMonth(firstDay.Format(monthLayout)); err != nil {
		return first, last, false, err
	}
	if last, err = warehouse.ParseMonth(lastDay.Format(monthLayout)); err != nil {
		return first, last, false, err
	}
	return first, last, true, nil
}
