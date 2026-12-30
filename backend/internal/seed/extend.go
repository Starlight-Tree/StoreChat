package seed

// 元の DB に、固定のデータの続きを、1 日ずつ足す（docs/adr/0090-daily-synthetic-data.md）。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// ErrExtended は、元の DB に、固定のデータより後の日の行があることを表す。入れ直すと、その行が消える。
var ErrExtended = errors.New("元の DB に、固定のデータより後の日の行があります")

// ExtendDatabase は、元の DB の最後の日の次の日から until までの行を足し、足した日数を返す。足す日が無ければ、何もしない。
// 1 日を 1 つのトランザクションで、全部の表に入れる。前からある行には触らない。途中で失敗したら、その前の日までが残る。
func ExtendDatabase(ctx context.Context, pool *pgxpool.Pool, config Config, until time.Time) (added int, err error) {
	last, err := lastDay(ctx, pool)
	if err != nil {
		return 0, err
	}
	if last.Before(config.To) {
		return 0, fmt.Errorf("元の DB の最後の日が %s です。先に、%s までのデータを入れてください（sources -database）",
			last.Format(time.DateOnly), config.To.Format(time.DateOnly))
	}
	if !until.After(last) {
		return 0, nil
	}
	state, err := readState(ctx, pool, last)
	if err != nil {
		return 0, err
	}
	daily := NewDaily(config)
	for state.Last.Before(until) {
		rows, next, err := daily.Next(state)
		if err != nil {
			return added, err
		}
		if err := insertDay(ctx, pool, rows); err != nil {
			return added, fmt.Errorf("%s を足せません: %w", next.Last.Format(time.DateOnly), err)
		}
		slog.Info("1 日分を足しました。", "day", next.Last.Format(time.DateOnly), "sales", len(rows.Sales), "visits", len(rows.Visits), "orders", len(rows.PurchaseOrders))
		state = next
		added++
	}
	return added, nil
}

// dailyTables は、毎日、行が入る表（発注は、出さない日もあるので除く）。最後の日が、そろっているはず。
var dailyTables = []string{"pos.sales_daily", "pos.hourly_sales", "pos.store_daily", "inventory.inventory_daily", "members.member_visits", "weather.weather_daily"}

// lastDay は、元の DB の最後の日。表の間でずれていれば、エラーにする（ずれたまま足すと、欠けた日が残る）。
func lastDay(ctx context.Context, pool *pgxpool.Pool) (time.Time, error) {
	var last time.Time
	for _, table := range dailyTables {
		var day *time.Time
		if err := pool.QueryRow(ctx, "SELECT max(day_date) FROM "+table).Scan(&day); err != nil {
			return last, fmt.Errorf("元の DB の %s を読めません（空なら、先に sources -database を流す）: %w", table, err)
		}
		if day == nil {
			return last, fmt.Errorf("元の DB の %s に、行がありません。先に sources -database を流してください", table)
		}
		if !last.IsZero() && !day.Equal(last) {
			return last, fmt.Errorf("元の DB の最後の日が、表の間でずれています（%s は %s、%s は %s）",
				dailyTables[0], last.Format(time.DateOnly), table, day.Format(time.DateOnly))
		}
		last = *day
	}
	return last, nil
}

// readState は、元の DB から、最後の日 last の State を読む。
func readState(ctx context.Context, pool *pgxpool.Pool, last time.Time) (State, error) {
	state := State{Last: last, Stock: map[Pair]int{}, Deviation: map[int]int{}}
	var pair Pair
	var units, region int
	read := func(name, query string, args []any, into []any, each func()) error {
		rows, err := pool.Query(ctx, query, args...)
		if err == nil {
			_, err = pgx.ForEachRow(rows, into, func() error { each(); return nil })
		}
		if err != nil {
			return fmt.Errorf("元の DB の%sを読めません: %w", name, err)
		}
		return nil
	}
	if err := read("在庫", "SELECT store_id, product_id, stock_end FROM inventory.inventory_daily WHERE day_date = $1", []any{last},
		[]any{&pair.StoreID, &pair.ProductID, &units}, func() { state.Stock[pair] = units }); err != nil {
		return state, err
	}
	var order PurchaseOrder
	if err := read("発注", `SELECT day_date, store_id, product_id, arrives_on, units FROM inventory.purchase_orders
			WHERE arrives_on > $1 ORDER BY day_date, store_id, product_id`, []any{last},
		[]any{&order.OrderedOn, &order.StoreID, &order.ProductID, &order.ArrivesOn, &order.Units}, func() { state.Open = append(state.Open, order) }); err != nil {
		return state, err
	}
	if err := read("気温", "SELECT region_id, mean_temp_tenths - normal_temp_tenths FROM weather.weather_daily WHERE day_date = $1", []any{last},
		[]any{&region, &units}, func() { state.Deviation[region] = units }); err != nil {
		return state, err
	}
	err := read("来店", "SELECT max(visit_id) FROM members.member_visits", nil, []any{&state.LastVisit}, func() {})
	return state, err
}

// insertDay は、1 日の行を、全部の表に、1 つのトランザクションで入れる。
func insertDay(ctx context.Context, pool *pgxpool.Pool, rows *Dataset) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, table := range sourceTables(rows) {
			if table.count == 0 { // 一覧の表と、発注の無い日
				continue
			}
			meta, err := warehouse.ParseTable(table.name)
			if err != nil {
				return err
			}
			content, err := rowsAsCSV(table)
			if err != nil {
				return err
			}
			name := string(meta.System) + "." + table.name
			if _, err := tx.Conn().PgConn().CopyFrom(ctx, content, "COPY "+name+" ("+strings.Join(table.columns, ", ")+") FROM STDIN (FORMAT csv)"); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		return nil
	})
}

// RefillDatabase は、元の DB の systems の表を、data の中身にそろえる（WriteDatabase）。data より後の日の行があれば、
// 消してしまうので、断って ErrExtended を返す。reset のときだけ、消してそろえる。
func RefillDatabase(ctx context.Context, pool *pgxpool.Pool, data *Dataset, systems []warehouse.System, reset bool) error {
	if !reset {
		if err := refuseExtended(ctx, pool, data.Days[len(data.Days)-1].Date, systems); err != nil {
			return err
		}
	}
	return WriteDatabase(ctx, pool, data, systems)
}

func refuseExtended(ctx context.Context, pool *pgxpool.Pool, last time.Time, systems []warehouse.System) error {
	for _, table := range dailyTables {
		system, _, _ := strings.Cut(table, ".")
		if !slices.Contains(systems, warehouse.System(system)) {
			continue
		}
		var exists, extended bool
		if err := pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			return fmt.Errorf("元の DB の表を調べられません: %w", err)
		}
		if !exists {
			continue
		}
		if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+" WHERE day_date > $1)", last).Scan(&extended); err != nil {
			return fmt.Errorf("元の DB の %s を読めません: %w", table, err)
		}
		if extended {
			return fmt.Errorf("%w（%s に、%s より後の日）。消して入れ直すときだけ、-reset を付けてください", ErrExtended, table, last.Format(time.DateOnly))
		}
	}
	return nil
}
