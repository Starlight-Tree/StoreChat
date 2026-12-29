package analytics

import (
	"errors"
	"sort"
	"time"
)

// ErrNoAggregates は、集計テーブルにまだ行がないことを表す（日次の集計が、まだ流れていない）。
var ErrNoAggregates = errors.New("集計がまだありません")

// Sums は、集計テーブル（agg_store_month）の、店舗 × 月の 1 行。足し算できる数だけを持つ。
// 割り算（客単価・欠品率・在庫回転率・リピート率ほか）は、読むときに、下のメソッドでする（docs/adr/0042-warehouse-batch.md）。
type Sums struct {
	Sales            int64 // 売上（円）
	Units            int64 // 販売数
	Customers        int64 // 客数
	MonthEndStock    int64 // 月末の在庫
	Received         int64 // 入荷
	StockoutItemDays int64 // 欠品した「商品 × 日」
	ItemDays         int64 // 全部の「商品 × 日」
	StockDaySum      int64 // 日ごとの在庫を、全部の日で足した数
	StockDays        int   // 在庫のデータがある日の数
	Visits           int64 // 会員の来店の回数
	VisitingMembers  int64 // その月に来た会員（同じ人は 1 人）
	RepeatMembers    int64 // そのうち 2 回以上来た会員
	MemberAmount     int64 // 会員の購入額（円）
}

// Empty は、記録のない月か。集計は全店舗に行を作るので、まだ開いていない・閉店した店舗の月は、全部 0 の行になる。
func (s Sums) Empty() bool { return s == Sums{} }

// Plus は、2 つの行を足した合計。割り算は、足してから行う。在庫の日数は、長いほう（店舗どうしで同じ）。
func (s Sums) Plus(other Sums) Sums {
	return Sums{
		Sales: s.Sales + other.Sales, Units: s.Units + other.Units, Customers: s.Customers + other.Customers,
		MonthEndStock: s.MonthEndStock + other.MonthEndStock, Received: s.Received + other.Received,
		StockoutItemDays: s.StockoutItemDays + other.StockoutItemDays, ItemDays: s.ItemDays + other.ItemDays,
		StockDaySum: s.StockDaySum + other.StockDaySum, StockDays: max(s.StockDays, other.StockDays),
		Visits: s.Visits + other.Visits, VisitingMembers: s.VisitingMembers + other.VisitingMembers,
		RepeatMembers: s.RepeatMembers + other.RepeatMembers, MemberAmount: s.MemberAmount + other.MemberAmount,
	}
}

// Ratio は、number ÷ denominator。割る数が 0 のときは「ない」（nil）。
func Ratio(number, denominator int64) *float64 {
	if denominator == 0 {
		return nil
	}
	value := float64(number) / float64(denominator)
	return &value
}

// SpendPerCustomer は、客単価（売上 ÷ 客数）。
func (s Sums) SpendPerCustomer() *float64 { return Ratio(s.Sales, s.Customers) }

// StockoutRate は、欠品率（欠品した「商品 × 日」÷ 全部の「商品 × 日」）。
func (s Sums) StockoutRate() *float64 { return Ratio(s.StockoutItemDays, s.ItemDays) }

// Turnover は、在庫回転率（月の販売数 ÷ 日ごとの在庫の平均）。チャットの回転率と同じ。在庫がなければ「ない」。
func (s Sums) Turnover() *float64 {
	if s.StockDays == 0 || s.StockDaySum == 0 {
		return nil
	}
	average := float64(s.StockDaySum) / float64(s.StockDays)
	value := float64(s.Units) / average
	return &value
}

// RepeatRate は、リピート率（2 回以上来た会員 ÷ 来た会員）。
func (s Sums) RepeatRate() *float64 { return Ratio(s.RepeatMembers, s.VisitingMembers) }

// AmountPerVisit は、1 回あたりの購入額（会員の購入額 ÷ 来店の回数）。
func (s Sums) AmountPerVisit() *float64 { return Ratio(s.MemberAmount, s.Visits) }

// MemberShare は、会員の売上の割合（会員の購入額 ÷ 売上）。
func (s Sums) MemberShare() *float64 { return Ratio(s.MemberAmount, s.Sales) }

// Figures は、ある月の数と、12 か月前の同じ範囲の数。前の年の行がなければ LastYear は nil。
// データが月の途中までの月の LastYear は、同じ日までの売上と客数だけ（ほかの数は 0）。
type Figures struct {
	Sums
	LastYear *Sums
}

// SalesGrowth は、売上の前年比（今の売上 ÷ 前の年の売上）。
func (f Figures) SalesGrowth() *float64 {
	if f.LastYear == nil {
		return nil
	}
	return Ratio(f.Sales, f.LastYear.Sales)
}

// CustomersGrowth は、客数の前年比。
func (f Figures) CustomersGrowth() *float64 {
	if f.LastYear == nil {
		return nil
	}
	return Ratio(f.Customers, f.LastYear.Customers)
}

// SpendGrowth は、客単価の前年比。
func (f Figures) SpendGrowth() *float64 {
	if f.LastYear == nil {
		return nil
	}
	now, before := f.SpendPerCustomer(), f.LastYear.SpendPerCustomer()
	if now == nil || before == nil || *before == 0 {
		return nil
	}
	value := *now / *before
	return &value
}

// StoreRef は、店舗の番号と名前。
type StoreRef struct {
	ID   int
	Name string
}

// StoreFigures は、1 店舗のある月の数。
type StoreFigures struct {
	StoreID   int
	StoreName string
	Figures
}

// RegionFigures は、1 地域のある月の数。その地域の店舗の行を足したもの。
type RegionFigures struct {
	RegionID   int
	RegionName string
	Figures
}

// TrendPoint は、月別の推移の 1 点（売上と客数）。LastYear の付く値は、前の年の同じ月（データが月の途中までの月は、同じ日まで）。データがなければ nil。
type TrendPoint struct {
	Month             time.Time
	Sales             int64
	SalesLastYear     *int64
	Customers         int64
	CustomersLastYear *int64
}

// Spend は、その月の客単価（売上 ÷ 客数）。客数が 0 なら「ない」。
func (p TrendPoint) Spend() *float64 { return Ratio(p.Sales, p.Customers) }

// SpendLastYear は、前の年の同じ月の客単価。前の年のデータがない・客数が 0 なら「ない」。
func (p TrendPoint) SpendLastYear() *float64 {
	if p.SalesLastYear == nil || p.CustomersLastYear == nil {
		return nil
	}
	return Ratio(*p.SalesLastYear, *p.CustomersLastYear)
}

// HourSales は、時間帯別の売上。
type HourSales struct {
	Hour  int // 時（8〜21）
	Sales int64
}

// ProductMonth は、商品のある月の集計（agg_product_month・agg_store_product_month の 1 行に、商品とカテゴリの名前を付けたもの）。
type ProductMonth struct {
	ProductID, CategoryID     int
	ProductName, CategoryName string
	Sales, Units              int64
	StockoutDays, ItemDays    int64
	Rank                      int    // 売上の大きい順
	CumulativeSales           int64  // この順位までの売上の累計
	Class                     string // ABC 分析のランク（A・B・C）
}

// MonthlyReport は、集計のページと Excel が出す、ある月の集計。
type MonthlyReport struct {
	Month  time.Time
	Months []time.Time // 選べる月（新しい順）

	From, To               time.Time // その月の、集計した期間（To の日を含む。MonthPeriod）
	CompareFrom, CompareTo time.Time // 比べた、前の年の期間（PeriodMonthsAgo）

	Scope   *StoreRef  // 見ている店舗。nil なら、見られる店舗の全部
	Choices []StoreRef // 選べる店舗（店長は担当の 1 店舗だけ）

	Total   Figures         // Stores の合計
	Stores  []StoreFigures  // 見ている店舗ごとの数
	Regions []RegionFigures // 地域ごとの小計（地域の順）。全店を見るときだけ。店舗を選んだときと、店長には、空

	Trend    []TrendPoint   // その月までの 12 か月
	Hours    []HourSales    // 時間の順
	Products []ProductMonth // 売上の大きい順（全部）
}

// Partial は、データが月の途中までの集計か。前の年は、同じ日までの数と比べている（docs/adr/0088-month-to-date.md）。
func (r MonthlyReport) Partial() bool {
	return !r.To.IsZero() && r.To.Before(r.Month.AddDate(0, 1, -1))
}

// ClassSummary は、ABC 分析のランクごとの商品の数と売上。
type ClassSummary struct {
	Class    string
	Products int
	Sales    int64
}

// TopProduct は、売上の順位の 1 行。CumulativeShare は、この順位までの累計 ÷ 全部の売上。
type TopProduct struct {
	ProductMonth
	CumulativeShare float64
}

// CategorySales は、カテゴリ別の売上。
type CategorySales struct {
	CategoryID   int
	CategoryName string
	Sales        int64
}

// StockoutProduct は、欠品が多い商品。
type StockoutProduct struct {
	ProductID    int
	ProductName  string
	CategoryName string
	Days         int64 // 欠品した「店舗 × 日」
	ItemDays     int64 // 全部の「店舗 × 日」
}

// ProductSummary は、商品の集計から出す、商品のタブの中身。
type ProductSummary struct {
	Products      int
	CategoryCount int
	Classes       []ClassSummary // A・B・C の 3 つ
	Top           []TopProduct
	Categories    []CategorySales // 売上の大きい順
	Stockouts     []StockoutProduct
}

// 画面に出す、上位の商品と、欠品の多い商品の数
const (
	TopProducts    = 10
	ShownStockouts = 5
)

// Summarize は、商品の集計（売上の大きい順）から、ランクごとの数・上位・カテゴリ別・欠品の多い商品を出す。
func Summarize(products []ProductMonth) ProductSummary {
	summary := ProductSummary{Products: len(products), Classes: []ClassSummary{{Class: "A"}, {Class: "B"}, {Class: "C"}}}
	var total int64
	for _, product := range products {
		total += product.Sales
	}
	byCategory := map[int]*CategorySales{}
	for _, product := range products {
		for i := range summary.Classes {
			if summary.Classes[i].Class == product.Class {
				summary.Classes[i].Products++
				summary.Classes[i].Sales += product.Sales
			}
		}
		if len(summary.Top) < TopProducts {
			ranked := TopProduct{ProductMonth: product}
			if total != 0 {
				ranked.CumulativeShare = float64(product.CumulativeSales) / float64(total)
			}
			summary.Top = append(summary.Top, ranked)
		}
		category := byCategory[product.CategoryID]
		if category == nil {
			category = &CategorySales{CategoryID: product.CategoryID, CategoryName: product.CategoryName}
			byCategory[product.CategoryID] = category
		}
		category.Sales += product.Sales
		if product.StockoutDays > 0 {
			summary.Stockouts = append(summary.Stockouts, StockoutProduct{
				ProductID: product.ProductID, ProductName: product.ProductName, CategoryName: product.CategoryName,
				Days: product.StockoutDays, ItemDays: product.ItemDays})
		}
	}
	summary.CategoryCount = len(byCategory)
	for _, category := range byCategory {
		summary.Categories = append(summary.Categories, *category)
	}
	sort.Slice(summary.Categories, func(i, j int) bool {
		if summary.Categories[i].Sales != summary.Categories[j].Sales {
			return summary.Categories[i].Sales > summary.Categories[j].Sales
		}
		return summary.Categories[i].CategoryID < summary.Categories[j].CategoryID
	})
	sort.SliceStable(summary.Stockouts, func(i, j int) bool {
		if summary.Stockouts[i].Days != summary.Stockouts[j].Days {
			return summary.Stockouts[i].Days > summary.Stockouts[j].Days
		}
		return summary.Stockouts[i].ProductID < summary.Stockouts[j].ProductID
	})
	if len(summary.Stockouts) > ShownStockouts {
		summary.Stockouts = summary.Stockouts[:ShownStockouts]
	}
	return summary
}
