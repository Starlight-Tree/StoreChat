// Package analytics は、売上などの集計の問いと結果の型、期間と比べ方の規則。
// DB・HTTP・AI には依存しない。SQL は、子の analytics/postgres にある。
package analytics

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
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

// 切り口の呼び方
var dimensionLabels = map[Dimension]string{
	Month: "月別", Store: "店舗別", Hour: "時間帯別", Region: "地域別", Category: "カテゴリ別", Product: "商品別",
}

// Label は、切り口の呼び方（「店舗別」）。
func (d Dimension) Label() string { return dimensionLabels[d] }

// DimensionText は、切り口を「月別・店舗別」の形にする。
func DimensionText(groupBy []Dimension) string {
	labels := make([]string, len(groupBy))
	for i, dimension := range groupBy {
		labels[i] = dimension.Label()
	}
	return strings.Join(labels, "・")
}

// 選べる切り口。DB につなぐ側は、ここにある切り口ごとに、SQL の部品を持つ
var dimensions = []Dimension{Month, Store, Hour, Region, Category, Product}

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

// MonthsBefore は、比べる相手が、何か月前か。比べない（空）ときや、一覧にないときは 0。
func (c Comparison) MonthsBefore() int { return monthsBefore[c] }

// ErrInvalidQuery は、指定が仕様に合わないことを表す。
var ErrInvalidQuery = errors.New("集計の指定に誤りがあります")

// Query は、売上の集計の指定。From と To は、両方指定するか、両方省く。To の日を含む。
// Compare を指定すると、期間は 1 つの月の中にする。省くと、データの最終日の月。
type Query struct {
	GroupBy    []Dimension
	From, To   *time.Time
	Compare    Comparison // 空なら比べない
	ProductIDs []int      // 商品で絞る。空なら絞らない（docs/adr/0071-product-sales.md）
}

// Validate は、指定が仕様に合うかを確かめる。
func (q Query) Validate() error {
	if len(q.GroupBy) == 0 {
		return fmt.Errorf("%w: 切り口がありません", ErrInvalidQuery)
	}
	for i, dimension := range q.GroupBy {
		if !slices.Contains(dimensions, dimension) {
			return fmt.Errorf("%w: 一覧にない切り口です", ErrInvalidQuery)
		}
		if slices.Contains(q.GroupBy[:i], dimension) {
			return fmt.Errorf("%w: 同じ切り口が 2 回あります", ErrInvalidQuery)
		}
		if slices.Contains(q.GroupBy, Hour) && !slices.Contains(hourlyDimensions, dimension) {
			return fmt.Errorf("%w: 時間帯とは組み合わせられない切り口です", ErrInvalidQuery)
		}
	}
	for i, id := range q.ProductIDs {
		if id <= 0 || slices.Contains(q.ProductIDs[:i], id) {
			return fmt.Errorf("%w: 商品の番号が正しくありません", ErrInvalidQuery)
		}
	}
	if len(q.ProductIDs) > 0 && slices.Contains(q.GroupBy, Hour) {
		return fmt.Errorf("%w: 時間帯別の売上は、商品ごとには持っていません", ErrInvalidQuery)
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
	if q.From != nil && !FirstOfMonth(*q.From).Equal(FirstOfMonth(*q.To)) {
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

	Filter *ProductFilter // 絞った商品。絞っていなければ nil
}

// ProductFilter は、売上を絞った商品。
type ProductFilter struct {
	Word     string // 商品を探した言葉。番号だけで絞ったときは空
	Products []Entity
}

// Label は、絞った商品の呼び名（「牛乳」「「ヨーグルト」を含む 9 商品」）。
func (f ProductFilter) Label() string {
	if len(f.Products) == 1 {
		return f.Products[0].Name
	}
	count := fmt.Sprintf("%d 商品", len(f.Products))
	if f.Word == "" {
		return count
	}
	return "「" + f.Word + "」を含む " + count
}

// MaxRows は、1 回の集計で返す行の数の上限（docs/adr/0024-result-row-limit.md）。
const MaxRows = 5000

// TooManyRowsMessage は、結果が多すぎるときに、利用者へ伝える文。API と質問・ガイドで同じにする。
const TooManyRowsMessage = "結果が多すぎます。期間か、分け方を絞ってください。"

// ErrTooManyRows は、集計の結果が MaxRows 行を超えることを表す。
var ErrTooManyRows = errors.New("集計の結果の行が多すぎます")

// AddComparison は、rows の各行に、同じ切り口の before の売上額と、その比を入れる。
func AddComparison(rows, before []Row) {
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
