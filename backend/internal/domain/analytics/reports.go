package analytics

import "time"

// CatalogCategory は、商品のカテゴリ。
type CatalogCategory struct {
	ID   int
	Name string
}

// CatalogProduct は、選べる商品。
type CatalogProduct struct {
	ID         int
	Name       string
	CategoryID int
}

// Catalog は、ガイドで選べるもの（docs/adr/0019-guide-mode.md）。
type Catalog struct {
	From, To   time.Time // データがある期間
	Stores     []Entity
	Categories []CatalogCategory
	Products   []CatalogProduct
}

// EntityKind は、名前が指すものの種類。
type EntityKind string

const (
	ProductEntity  EntityKind = "product"
	RegionEntity   EntityKind = "region"
	StoreEntity    EntityKind = "store"
	CategoryEntity EntityKind = "category"
)

// Entity は、名前に当てはまった店舗・地域・商品。
type Entity struct {
	Kind EntityKind
	ID   int
	Name string
}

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
