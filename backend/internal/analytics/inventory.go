package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/domain/access"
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
		FROM v_inventory_store_month WHERE year_month = $1 AND ($2::int IS NULL OR store_id = $2)
		ORDER BY store_id`, report.Month, access.StoreID(ctx))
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

// 欠品の多い商品として並べる数
const shownStockouts = 20

// ProductStockout は、商品の 1 か月の欠品の日数。
type ProductStockout struct {
	ProductID   int
	ProductName string
	Days        int // 欠品した「店舗×日」の数
}

// StockoutReport は、ある月の欠品の多い商品。
type StockoutReport struct {
	Month time.Time
	Rows  []ProductStockout // 多い順
}

// Stockouts は、month の月に欠品のあった商品を、日数の多い順に返す（D-07）。month が nil なら、データの最終日の月。
func (s *Sales) Stockouts(ctx context.Context, month *time.Time) (StockoutReport, error) {
	report := StockoutReport{}
	var err error
	if report.Month, err = s.monthOrLatest(ctx, month); err != nil {
		return StockoutReport{}, err
	}
	query, args := `
		SELECT product_id::int, product_name, stockout_days::int
		FROM v_stockouts_product_month WHERE year_month = $1 AND stockout_days > 0
		ORDER BY stockout_days DESC, product_id LIMIT $2`, []any{report.Month, shownStockouts}
	// 店長には、担当の店舗の分だけを数える。上のビューは、店舗を合計していて絞れない
	if store, limited := access.Limited(ctx); limited {
		query, args = `
		SELECT product_id::int, product_name, stockout_days::int
		FROM v_stockouts_store_product_month WHERE year_month = $1 AND stockout_days > 0 AND store_id = $3
		ORDER BY stockout_days DESC, product_id LIMIT $2`, []any{report.Month, shownStockouts, store.ID}
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return StockoutReport{}, fmt.Errorf("欠品を集計できません: %w", err)
	}
	if report.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ProductStockout]); err != nil {
		return StockoutReport{}, fmt.Errorf("欠品の集計を読めません: %w", err)
	}
	return report, nil
}
