package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// StoreInventory は、店舗の 1 か月の在庫の指標。
type StoreInventory struct {
	StoreID     int
	StoreName   string
	UnitsSold   int64
	AvgStock    float64  // 日ごとの期末在庫の合計の、月の平均
	Turnover    *float64 // 販売数 ÷ 平均在庫。在庫がなければ nil
	SellThrough *float64 // 販売数 ÷（販売数 ＋ 月末在庫）。どちらもなければ nil
}

// InventoryReport は、ある月の在庫の指標。
type InventoryReport struct {
	Month time.Time // 月の 1 日
	Rows  []StoreInventory
}

// Inventory は、month の月の回転率と販売率を、店舗ごとに返す（D-07）。month が nil なら、データの最終日の月。
func (s *Sales) Inventory(ctx context.Context, month *time.Time) (InventoryReport, error) {
	report := InventoryReport{}
	var err error
	if report.Month, err = s.monthOrLatest(ctx, month); err != nil {
		return InventoryReport{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT store_id::int, store_name, units_sold::bigint, avg_stock::float8, turnover::float8, sell_through::float8
		FROM v_inventory_store_month WHERE year_month = $1 ORDER BY store_id`, report.Month)
	if err != nil {
		return InventoryReport{}, fmt.Errorf("在庫を集計できません: %w", err)
	}
	if report.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[StoreInventory]); err != nil {
		return InventoryReport{}, fmt.Errorf("在庫の集計を読めません: %w", err)
	}
	return report, nil
}

// monthOrLatest は、month の月の 1 日。nil なら、データの最終日の月の 1 日。
func (s *Sales) monthOrLatest(ctx context.Context, month *time.Time) (time.Time, error) {
	if month != nil {
		return firstOfMonth(*month), nil
	}
	_, last, err := s.DataPeriod(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return firstOfMonth(last), nil
}
