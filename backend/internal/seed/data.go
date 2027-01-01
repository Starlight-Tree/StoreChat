// Package seed は、架空の店舗データを作り、システムの DB（元の DB）か、システムごとのファイルと送り状に書く。アプリの DB には、日付とデータの情報を入れる。
//
// 同じ乱数の種からは、毎回同じデータになるようにする（docs/adr/0006-synthetic-data.md）。
//   - 乱数を使う順番を変えない（並列で作らない）
//   - map の取り出し順に頼らない
//   - 小数の掛け算は float64() で丸めてから足す
//   - math の指数・対数は、CPU で結果がわずかに変わりうる。使うのは、旬のずれ・店の日ごとの揺れ・気温の倍率だけ
package seed

import "time"

// Config は、作るデータの種と範囲。
type Config struct {
	Seed     uint64
	From, To time.Time // To の日を含む
	Members  int
	LeadDays map[int]int // カテゴリ → 入荷までの日数（発注した日から入荷の日まで）。無いカテゴリは 1 日（docs/adr/0066-order-lead-time.md）
	Events   bool        // 行事の時期だけ扱う商品を足すか（docs/adr/0079-event-order-deadline.md）
}

// Default は、docs/data-design.md の規模。
func Default() Config {
	return Config{
		Seed:    20261130,
		From:    date(2023, time.December, 1),
		To:      date(2026, time.November, 30),
		Members: 20000,
		// センター経由の日配品は、納品日の 2 日前に発注する（ADR-0066 の出典のアルビス）。ほかは 1 日前
		LeadDays: map[int]int{categoryDairy: 2},
		Events:   true,
	}
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Dataset は、DB に入れる全部のデータ。列は docs/design.md の DB スキーマ。
type Dataset struct {
	Seed              uint64
	To                time.Time // データの最後の日。Days（暦）は、それより先まであることがある
	Regions           []Region
	Categories        []Category
	Stores            []Store
	Products          []Product
	Days              []Day
	Sales             []Sale
	Inventory         []Inventory
	DeliverySchedules []DeliverySchedule
	LeadTimes         []LeadTime
	PurchaseOrders    []PurchaseOrder
	EventDates        []EventDate
	EventProducts     []EventProduct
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

// LeadTime は、商品の入荷までの日数。在庫のシステムのマスタ（docs/adr/0066-order-lead-time.md）。
type LeadTime struct {
	ProductID int
	Days      int // 発注した日から、入荷の日までの日数
}

// PurchaseOrder は、店舗 × 商品の発注の 1 つ。在庫のシステムの記録。届かなかった発注（その日の入庫は 0）も残る。
type PurchaseOrder struct {
	OrderedOn time.Time // 発注日（その日の終わりに出す）
	StoreID   int
	ProductID int
	ArrivesOn time.Time // 入荷の日（その日の朝に届く）
	Units     int
}

// EventDate は、行事の日の 1 つ。データの最後の日より先の分もある。在庫のシステムのマスタ（docs/adr/0079-event-order-deadline.md）。
type EventDate struct {
	EventID int
	Date    time.Time
	Name    string
}

// EventProduct は、行事の時期だけ扱う商品。行事の日の SellsBefore 日前から SellsAfter 日後まで扱う。
type EventProduct struct {
	ProductID   int
	EventID     int
	SellsBefore int
	SellsAfter  int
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
