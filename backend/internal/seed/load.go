package seed

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotEmpty は、DB にすでにデータがあることを表す。
var ErrNotEmpty = errors.New("DB にはすでにデータがあります")

// Load は、data を空の DB に入れる。全部入るか、何も入らないかのどちらか。
func Load(ctx context.Context, pool *pgxpool.Pool, data *Dataset, generatedOn time.Time) error {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM stores)").Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrNotEmpty
		}
		if err := copyTables(ctx, tx, data); err != nil {
			return err
		}
		if err := alignSequences(ctx, tx); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO dataset_info (info_key, info_value)
			VALUES ('last_day', $1), ('generated_on', $2), ('seed', $3)`,
			data.Days[len(data.Days)-1].Date.Format(time.DateOnly),
			generatedOn.Format(time.DateOnly),
			strconv.FormatUint(data.Seed, 10))
		return err
	})
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "ANALYZE")
	return err
}

func copyTables(ctx context.Context, tx pgx.Tx, d *Dataset) error {
	tables := []struct {
		name    string
		columns []string
		count   int
		row     func(i int) []any
	}{
		{"regions", []string{"region_id", "region_name"}, len(d.Regions), func(i int) []any {
			r := d.Regions[i]
			return []any{r.ID, r.Name}
		}},
		{"categories", []string{"category_id", "category_name"}, len(d.Categories), func(i int) []any {
			r := d.Categories[i]
			return []any{r.ID, r.Name}
		}},
		{"stores", []string{"store_id", "store_name", "region_id", "location_type"}, len(d.Stores), func(i int) []any {
			r := d.Stores[i]
			return []any{r.ID, r.Name, r.RegionID, r.LocationType}
		}},
		{"products", []string{"product_id", "product_name", "category_id", "base_price"}, len(d.Products), func(i int) []any {
			r := d.Products[i]
			return []any{r.ID, r.Name, r.CategoryID, r.BasePrice}
		}},
		{"calendar_days", []string{"day_date", "day_of_week", "is_holiday", "is_long_holiday"}, len(d.Days), func(i int) []any {
			r := d.Days[i]
			return []any{r.Date, r.DayOfWeek, r.IsHoliday, r.IsLongHoliday}
		}},
		{"sales_daily", []string{"day_date", "store_id", "product_id", "units", "price", "sales_amount", "on_promotion"}, len(d.Sales), func(i int) []any {
			r := d.Sales[i]
			return []any{r.Date, r.StoreID, r.ProductID, r.Units, r.Price, r.Amount, r.OnPromotion}
		}},
		{"inventory_daily", []string{"day_date", "store_id", "product_id", "stock_end", "received", "stocked_out"}, len(d.Inventory), func(i int) []any {
			r := d.Inventory[i]
			return []any{r.Date, r.StoreID, r.ProductID, r.StockEnd, r.Received, r.StockedOut}
		}},
		{"hourly_sales", []string{"day_date", "store_id", "hour", "sales_amount"}, len(d.Hourly), func(i int) []any {
			r := d.Hourly[i]
			return []any{r.Date, r.StoreID, r.Hour, r.Amount}
		}},
		{"store_daily", []string{"day_date", "store_id", "customers"}, len(d.StoreDays), func(i int) []any {
			r := d.StoreDays[i]
			return []any{r.Date, r.StoreID, r.Customers}
		}},
		{"members", []string{"member_id", "registered_on"}, len(d.Members), func(i int) []any {
			r := d.Members[i]
			return []any{r.ID, r.RegisteredOn}
		}},
		{"member_visits", []string{"visit_id", "member_id", "day_date", "store_id", "amount"}, len(d.Visits), func(i int) []any {
			r := d.Visits[i]
			return []any{r.ID, r.MemberID, r.Date, r.StoreID, r.Amount}
		}},
	}
	for _, table := range tables {
		source := pgx.CopyFromSlice(table.count, func(i int) ([]any, error) { return table.row(i), nil })
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{table.name}, table.columns, source); err != nil {
			return fmt.Errorf("%s: %w", table.name, err)
		}
	}
	return nil
}

// ID を指定して入れたので、次の自動採番を最大の ID に合わせる
func alignSequences(ctx context.Context, tx pgx.Tx) error {
	columns := [][2]string{
		{"regions", "region_id"}, {"categories", "category_id"}, {"stores", "store_id"},
		{"products", "product_id"}, {"members", "member_id"}, {"member_visits", "visit_id"},
	}
	for _, c := range columns {
		// 表と列の名前は上の固定の一覧だけ。値は混ぜない
		query := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s', '%s'), (SELECT max(%s) FROM %s))", c[0], c[1], c[1], c[0])
		if _, err := tx.Exec(ctx, query); err != nil {
			return fmt.Errorf("%s の採番: %w", c[0], err)
		}
	}
	return nil
}
