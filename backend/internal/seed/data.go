// Package seed は、架空の店舗データを作り、システムごとのファイルと送り状に書く。DB には、日付とデータの情報を入れる。
//
// 同じ乱数の種からは、毎回同じデータになるようにする（docs/adr/0006-synthetic-data.md）。
//   - 乱数を使う順番を変えない（並列で作らない）
//   - map の取り出し順に頼らない
//   - 小数の掛け算は float64() で丸めてから足す
//   - math の指数・対数は、CPU で結果がわずかに変わりうるので使わない
package seed

import "time"

// Config は、作るデータの種と範囲。
type Config struct {
	Seed     uint64
	From, To time.Time // To の日を含む
	Members  int
}

// Default は、docs/data-design.md の規模。
func Default() Config {
	return Config{
		Seed:    20261130,
		From:    date(2023, time.December, 1),
		To:      date(2026, time.November, 30),
		Members: 20000,
	}
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Dataset は、DB に入れる全部のデータ。列は docs/design.md の DB スキーマ。
type Dataset struct {
	Seed              uint64
	Regions           []Region
	Categories        []Category
	Stores            []Store
	Products          []Product
	Days              []Day
	Sales             []Sale
	Inventory         []Inventory
	DeliverySchedules []DeliverySchedule
	Weather           []Weather
	Hourly            []HourlySale
	StoreDays         []StoreDay
	Members           []Member
	Visits            []Visit
}

type Region struct {
	ID   int
	Name string
}

type Category struct {
	ID   int
	Name string
}

type Store struct {
	ID           int
	Name         string
	RegionID     int
	LocationType string // station か suburb
}

type Product struct {
	ID         int
	Name       string
	CategoryID int
	BasePrice  int
}

type Day struct {
	Date          time.Time
	DayOfWeek     int // 1 が月曜
	IsHoliday     bool
	IsLongHoliday bool
}

type Sale struct {
	Date        time.Time
	StoreID     int
	ProductID   int
	Units       int
	Price       int
	Amount      int
	OnPromotion bool
}

// DeliverySchedule は、店舗 × カテゴリの入庫の曜日の 1 つ（1 が月曜）。在庫のシステムのマスタ。
type DeliverySchedule struct {
	StoreID    int
	CategoryID int
	DayOfWeek  int
}

type Inventory struct {
	Date       time.Time
	StoreID    int
	ProductID  int
	StockEnd   int
	Received   int
	StockedOut bool
}

type HourlySale struct {
	Date    time.Time
	StoreID int
	Hour    int
	Amount  int
}

type StoreDay struct {
	Date      time.Time
	StoreID   int
	Customers int
}

type Member struct {
	ID           int
	RegisteredOn time.Time
}

type Visit struct {
	ID       int
	MemberID int
	Date     time.Time
	StoreID  int
	Amount   int
}
