// Package analytics は、集計をする。SQL は先に用意したものだけを実行する（docs/adr/0003-database.md）。
package analytics

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/domain/access"
)

// Dimension は、切り口。
type Dimension string

const (
	Month    Dimension = "month"
	Store    Dimension = "store"
	Hour     Dimension = "hour"
	Region   Dimension = "region"
	Category Dimension = "category"
	Product  Dimension = "product"
)

// 切り口ごとの SQL の部品。SQL の文に入るのは、ここに書いたものだけ
var dimensions = map[Dimension]struct{ group, order string }{
	Month:    {group: "year_month", order: "year_month"},
	Store:    {group: "store_id, store_name", order: "store_id"},
	Hour:     {group: "hour", order: "hour"},
	Region:   {group: "region_id, region_name", order: "region_id"},
	Category: {group: "category_id, category_name", order: "category_id"},
	Product:  {group: "product_id, product_name", order: "product_id"},
}

// 時間帯の切り口と一緒に使えるもの。時間帯別の売上は、商品ごとには持っていない
var hourlyDimensions = []Dimension{Hour, Month, Store, Region}

// Comparison は、何と比べるか（D-09）。
type Comparison string

const (
	PreviousMonth Comparison = "previous_month" // 前月比
	PreviousYear  Comparison = "previous_year"  // 前年同月比
)

// 比べる相手が、何か月前か
var monthsBefore = map[Comparison]int{PreviousMonth: 1, PreviousYear: 12}

// ErrInvalidQuery は、指定が仕様に合わないことを表す。
var ErrInvalidQuery = errors.New("集計の指定に誤りがあります")

// Query は、売上の集計の指定。From と To は、両方指定するか、両方省く。To の日を含む。
// Compare を指定すると、期間は 1 つの月の中にする。省くと、データの最終日の月。
type Query struct {
	GroupBy  []Dimension
	From, To *time.Time
	Compare  Comparison // 空なら比べない
}

// Validate は、指定が仕様に合うかを確かめる。
func (q Query) Validate() error {
	if len(q.GroupBy) == 0 {
		return fmt.Errorf("%w: 切り口がありません", ErrInvalidQuery)
	}
	for i, dimension := range q.GroupBy {
		if _, ok := dimensions[dimension]; !ok {
			return fmt.Errorf("%w: 一覧にない切り口です", ErrInvalidQuery)
		}
		if slices.Contains(q.GroupBy[:i], dimension) {
			return fmt.Errorf("%w: 同じ切り口が 2 回あります", ErrInvalidQuery)
		}
		if slices.Contains(q.GroupBy, Hour) && !slices.Contains(hourlyDimensions, dimension) {
			return fmt.Errorf("%w: 時間帯とは組み合わせられない切り口です", ErrInvalidQuery)
		}
	}
	if err := checkPeriod(q.From, q.To); err != nil {
		return err
	}
	if q.Compare == "" {
		return nil
	}
	if _, ok := monthsBefore[q.Compare]; !ok {
		return fmt.Errorf("%w: 一覧にない比べ方です", ErrInvalidQuery)
	}
	if slices.Contains(q.GroupBy, Month) {
		return fmt.Errorf("%w: 比べるときは、月の切り口を使えません", ErrInvalidQuery)
	}
	if q.From != nil && !firstOfMonth(*q.From).Equal(firstOfMonth(*q.To)) {
		return fmt.Errorf("%w: 比べる期間は、1 つの月の中にしてください", ErrInvalidQuery)
	}
	return nil
}

// checkPeriod は、期間の指定が、両方あるか両方なくて、順番が正しいことを確かめる。
func checkPeriod(from, to *time.Time) error {
	if (from == nil) != (to == nil) {
		return fmt.Errorf("%w: 期間の最初と最後は、両方指定してください", ErrInvalidQuery)
	}
	if from != nil && from.After(*to) {
		return fmt.Errorf("%w: 期間の最初が、最後より後です", ErrInvalidQuery)
	}
	return nil
}

// Row は、結果の 1 行。切り口に選んでいない項目は、空になる。
type Row struct {
	Month        string // 例 "2026-11"
	StoreID      int
	StoreName    string
	Hour         int // 時（8〜21）
	RegionID     int
	RegionName   string
	CategoryID   int
	CategoryName string
	ProductID    int
	ProductName  string
	SalesAmount  int64 // 円

	CompareAmount *int64   // 比べる期間の売上額。データがなければ nil
	Ratio         *float64 // SalesAmount ÷ CompareAmount。比べられなければ nil
}

// Result は、集計の結果と、その期間と切り口。
type Result struct {
	GroupBy  []Dimension
	From, To time.Time
	Rows     []Row

	Compare                Comparison // 空なら比べていない
	CompareFrom, CompareTo time.Time
}

// MaxRows は、1 回の集計で返す行の数の上限（docs/adr/0024-result-row-limit.md）。
const MaxRows = 5000

// TooManyRowsMessage は、結果が多すぎるときに、利用者へ伝える文。API と質問・ガイドで同じにする。
const TooManyRowsMessage = "結果が多すぎます。期間か、分け方を絞ってください。"

// ErrTooManyRows は、集計の結果が MaxRows 行を超えることを表す。
var ErrTooManyRows = errors.New("集計の結果の行が多すぎます")

// Sales は、売上を集計する。
type Sales struct {
	pool    *pgxpool.Pool
	maxRows int
}

// NewSales は、pool の売上を集計する。
func NewSales(pool *pgxpool.Pool) *Sales { return &Sales{pool: pool, maxRows: MaxRows} }

// DataPeriod は、データの最初の日と最後の日を返す。
func (s *Sales) DataPeriod(ctx context.Context) (first, last time.Time, err error) {
	var from, to *time.Time
	if err := s.pool.QueryRow(ctx, "SELECT min(day_date), max(day_date) FROM sales_daily").Scan(&from, &to); err != nil {
		return first, last, fmt.Errorf("データの期間を調べられません: %w", err)
	}
	if from == nil || to == nil {
		return first, last, errors.New("売上のデータがありません")
	}
	return *from, *to, nil
}

// UpdatedOn は、データを作った日を返す。記録がなければ、ゼロの時刻。
func (s *Sales) UpdatedOn(ctx context.Context) (time.Time, error) {
	var value string
	err := s.pool.QueryRow(ctx, "SELECT info_value FROM dataset_info WHERE info_key = 'generated_on'").Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("データの更新日を調べられません: %w", err)
	}
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("データの更新日の形が違います: %w", err)
	}
	return day, nil
}

// Total は、売上額を切り口ごとに合計する。行は、切り口の順に昇順で並ぶ。
func (s *Sales) Total(ctx context.Context, query Query) (Result, error) {
	if err := query.Validate(); err != nil {
		return Result{}, err
	}
	result := Result{GroupBy: slices.Clone(query.GroupBy), Compare: query.Compare}
	if query.From != nil {
		var err error
		if result.From, result.To, err = s.cut(ctx, *query.From, *query.To); err != nil {
			return Result{}, err
		}
	} else {
		_, last, err := s.DataPeriod(ctx)
		if err != nil {
			return Result{}, err
		}
		// 期間を省くと、データの最終日の月までの 3 か月。比べるときは、最終日の月だけ
		months := 3
		if query.Compare != "" {
			months = 1
		}
		result.From, result.To = firstOfMonth(last).AddDate(0, 1-months, 0), last
	}

	rows, err := s.sum(ctx, query.GroupBy, result.From, result.To)
	if err != nil {
		return Result{}, err
	}
	result.Rows = rows
	if query.Compare != "" {
		result.CompareFrom, result.CompareTo = periodMonthsAgo(result.From, result.To, monthsBefore[query.Compare])
		before, err := s.sum(ctx, query.GroupBy, result.CompareFrom, result.CompareTo)
		if err != nil {
			return Result{}, err
		}
		compare(result.Rows, before)
	}
	return result, nil
}

// cut は、期間を、データがある範囲に切り詰める。データのない日まで「集計した期間」として根拠に出さないため。
// まったく重ならないときは、そのまま返す（結果は 0 行になる）。
func (s *Sales) cut(ctx context.Context, from, to time.Time) (time.Time, time.Time, error) {
	first, last, err := s.DataPeriod(ctx)
	if err != nil {
		return from, to, err
	}
	if to.Before(first) || from.After(last) {
		return from, to, nil
	}
	if from.Before(first) {
		from = first
	}
	if to.After(last) {
		to = last
	}
	return from, to, nil
}

// sum は、from から to まで（両端を含む）の売上額を、切り口ごとに合計する。
func (s *Sales) sum(ctx context.Context, groupBy []Dimension, from, to time.Time) ([]Row, error) {
	var groups, orders []string
	for _, dimension := range groupBy {
		groups = append(groups, dimensions[dimension].group)
		orders = append(orders, dimensions[dimension].order)
	}
	view := "v_sales"
	if slices.Contains(groupBy, Hour) {
		view = "v_hourly_sales"
	}
	// 値（期間と店舗）は $1〜$3 で渡す。文字をつなぐのは、上の固定の部品と、上限の数だけ。
	// 上限より 1 行多く読み、読めたら多すぎると見なして、そこで打ち切る
	sql := fmt.Sprintf(
		"SELECT %s, sum(sales_amount)::bigint AS sales_amount FROM %s "+
			"WHERE day_date BETWEEN $1 AND $2 AND ($3::int IS NULL OR store_id = $3) GROUP BY %s ORDER BY %s LIMIT %d",
		strings.Join(groups, ", "), view, strings.Join(groups, ", "), strings.Join(orders, ", "), s.maxRows+1)

	rows, err := s.pool.Query(ctx, sql, from, to, access.StoreID(ctx))
	if err != nil {
		return nil, fmt.Errorf("売上を集計できません: %w", err)
	}
	defer rows.Close()
	found := []Row{}
	for rows.Next() {
		row, err := scanRow(rows, groupBy)
		if err != nil {
			return nil, fmt.Errorf("集計の結果を読めません: %w", err)
		}
		found = append(found, row)
		if len(found) > s.maxRows {
			return nil, ErrTooManyRows
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("売上を集計できません: %w", err)
	}
	return found, nil
}

// compare は、rows の各行に、同じ切り口の before の売上額と、その比を入れる。
func compare(rows, before []Row) {
	amounts := make(map[Row]int64, len(before))
	for _, row := range before {
		amounts[key(row)] = row.SalesAmount
	}
	for i := range rows {
		amount, ok := amounts[key(rows[i])]
		if !ok {
			continue
		}
		rows[i].CompareAmount = &amount
		if amount != 0 {
			ratio := float64(rows[i].SalesAmount) / float64(amount)
			rows[i].Ratio = &ratio
		}
	}
}

// key は、行から切り口の値だけを残したもの。
func key(row Row) Row {
	row.SalesAmount, row.CompareAmount, row.Ratio = 0, nil, nil
	return row
}

// periodMonthsAgo は、from から to の期間を months か月前にずらす。1 日から月末までなら、移った先もまるごと 1 か月。
// 月の途中の期間は、同じ日付どうしにして、日数をそろえる。
func periodMonthsAgo(from, to time.Time, months int) (time.Time, time.Time) {
	wholeMonth := from.Day() == 1 && to.AddDate(0, 0, 1).Day() == 1
	return monthsAgo(from, months, false), monthsAgo(to, months, wholeMonth)
}

// monthsAgo は、day の months か月前の同じ日。toEnd のときと、移った先の月にその日がないときは、月末。
func monthsAgo(day time.Time, months int, toEnd bool) time.Time {
	first := firstOfMonth(day).AddDate(0, -months, 0)
	end := first.AddDate(0, 1, -1)
	if toEnd || day.Day() > end.Day() {
		return end
	}
	return first.AddDate(0, 0, day.Day()-1)
}

func scanRow(rows pgx.Rows, groupBy []Dimension) (Row, error) {
	var row Row
	var month time.Time
	var targets []any
	for _, dimension := range groupBy {
		switch dimension {
		case Month:
			targets = append(targets, &month)
		case Store:
			targets = append(targets, &row.StoreID, &row.StoreName)
		case Hour:
			targets = append(targets, &row.Hour)
		case Region:
			targets = append(targets, &row.RegionID, &row.RegionName)
		case Category:
			targets = append(targets, &row.CategoryID, &row.CategoryName)
		case Product:
			targets = append(targets, &row.ProductID, &row.ProductName)
		}
	}
	if err := rows.Scan(append(targets, &row.SalesAmount)...); err != nil {
		return Row{}, err
	}
	if !month.IsZero() {
		row.Month = month.Format("2006-01")
	}
	return row, nil
}
