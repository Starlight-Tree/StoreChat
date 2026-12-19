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

// Load は、空の DB に、data の日付の表と、データの情報だけを入れる。全部入るか、何も入らないかのどちらか。
// 一覧と日次のデータは、システムのファイルから、バッチが配る（docs/adr/0046-source-systems.md）。
// 日付がもう入っていれば、何もせず ErrNotEmpty を返す。
func Load(ctx context.Context, pool *pgxpool.Pool, data *Dataset, generatedOn time.Time) error {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM calendar_days)").Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrNotEmpty
		}
		days := pgx.CopyFromSlice(len(data.Days), func(i int) ([]any, error) {
			d := data.Days[i]
			return []any{d.Date, d.DayOfWeek, d.IsHoliday, d.IsLongHoliday}, nil
		})
		columns := []string{"day_date", "day_of_week", "is_holiday", "is_long_holiday"}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"calendar_days"}, columns, days); err != nil {
			return fmt.Errorf("calendar_days: %w", err)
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
