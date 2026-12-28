package seed

// レジ・在庫・会員のシステムの代わりに、生成したデータを、ファイルにして出す（docs/adr/0046-source-systems.md）。

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"storechat/internal/warehouse"
)

// FileStore は、ファイルの置き先（手元のフォルダ）。
type FileStore interface {
	// Put は、name（/ で区切った名前）に content を置く。同じ名前があれば、置き換える。
	Put(ctx context.Context, name string, content []byte) error
}

// sourceTable は、システムが出す表。列の順は、アプリの DB と BigQuery の表と同じ。
// どのシステムの表か、送り状に合計を書く列は、warehouse.Tables の決まりに従う。
type sourceTable struct {
	name    string
	columns []string
	count   int
	day     func(i int) time.Time // 月ごとの表の、行の日付。一覧の表は nil
	row     func(i int) []string
}

func sourceTables(d *Dataset) []sourceTable {
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	itoa, btoa := strconv.Itoa, strconv.FormatBool

	return []sourceTable{
		{"sales_daily",
			[]string{"day_date", "store_id", "product_id", "units", "price", "sales_amount", "on_promotion"},
			len(d.Sales), func(i int) time.Time { return d.Sales[i].Date }, func(i int) []string {
				r := d.Sales[i]
				return []string{date(r.Date), itoa(r.StoreID), itoa(r.ProductID), itoa(r.Units), itoa(r.Price), itoa(r.Amount), btoa(r.OnPromotion)}
			}},
		{"hourly_sales",
			[]string{"day_date", "store_id", "hour", "sales_amount"},
			len(d.Hourly), func(i int) time.Time { return d.Hourly[i].Date }, func(i int) []string {
				r := d.Hourly[i]
				return []string{date(r.Date), itoa(r.StoreID), itoa(r.Hour), itoa(r.Amount)}
			}},
		{"store_daily",
			[]string{"day_date", "store_id", "customers"},
			len(d.StoreDays), func(i int) time.Time { return d.StoreDays[i].Date }, func(i int) []string {
				r := d.StoreDays[i]
				return []string{date(r.Date), itoa(r.StoreID), itoa(r.Customers)}
			}},
		{"stores",
			[]string{"store_id", "store_name", "region_id", "location_type"},
			len(d.Stores), nil, func(i int) []string {
				r := d.Stores[i]
				return []string{itoa(r.ID), r.Name, itoa(r.RegionID), r.LocationType}
			}},
		{"products",
			[]string{"product_id", "product_name", "category_id", "base_price"},
			len(d.Products), nil, func(i int) []string {
				r := d.Products[i]
				return []string{itoa(r.ID), r.Name, itoa(r.CategoryID), itoa(r.BasePrice)}
			}},
		{"categories",
			[]string{"category_id", "category_name"},
			len(d.Categories), nil, func(i int) []string {
				r := d.Categories[i]
				return []string{itoa(r.ID), r.Name}
			}},
		{"regions",
			[]string{"region_id", "region_name"},
			len(d.Regions), nil, func(i int) []string {
				r := d.Regions[i]
				return []string{itoa(r.ID), r.Name}
			}},
		{"inventory_daily",
			[]string{"day_date", "store_id", "product_id", "stock_end", "received", "stocked_out"},
			len(d.Inventory), func(i int) time.Time { return d.Inventory[i].Date }, func(i int) []string {
				r := d.Inventory[i]
				return []string{date(r.Date), itoa(r.StoreID), itoa(r.ProductID), itoa(r.StockEnd), itoa(r.Received), btoa(r.StockedOut)}
			}},
		{"delivery_schedules",
			[]string{"store_id", "category_id", "day_of_week"},
			len(d.DeliverySchedules), nil, func(i int) []string {
				r := d.DeliverySchedules[i]
				return []string{itoa(r.StoreID), itoa(r.CategoryID), itoa(r.DayOfWeek)}
			}},
		{"purchase_orders",
			[]string{"day_date", "store_id", "product_id", "arrives_on", "units"},
			len(d.PurchaseOrders), func(i int) time.Time { return d.PurchaseOrders[i].OrderedOn }, func(i int) []string {
				r := d.PurchaseOrders[i]
				return []string{date(r.OrderedOn), itoa(r.StoreID), itoa(r.ProductID), date(r.ArrivesOn), itoa(r.Units)}
			}},
		{"lead_times",
			[]string{"product_id", "lead_days"},
			len(d.LeadTimes), nil, func(i int) []string {
				r := d.LeadTimes[i]
				return []string{itoa(r.ProductID), itoa(r.Days)}
			}},
		{"event_dates",
			[]string{"event_id", "event_date", "event_name"},
			len(d.EventDates), nil, func(i int) []string {
				r := d.EventDates[i]
				return []string{itoa(r.EventID), date(r.Date), r.Name}
			}},
		{"event_products",
			[]string{"product_id", "event_id", "sells_before", "sells_after"},
			len(d.EventProducts), nil, func(i int) []string {
				r := d.EventProducts[i]
				return []string{itoa(r.ProductID), itoa(r.EventID), itoa(r.SellsBefore), itoa(r.SellsAfter)}
			}},
		{"member_visits",
			[]string{"visit_id", "member_id", "day_date", "store_id", "amount"},
			len(d.Visits), func(i int) time.Time { return d.Visits[i].Date }, func(i int) []string {
				r := d.Visits[i]
				return []string{itoa(r.ID), itoa(r.MemberID), date(r.Date), itoa(r.StoreID), itoa(r.Amount)}
			}},
		{"weather_daily",
			[]string{"day_date", "region_id", "mean_temp_tenths", "normal_temp_tenths"},
			len(d.Weather), func(i int) time.Time { return d.Weather[i].Date }, func(i int) []string {
				r := d.Weather[i]
				return []string{date(r.Date), itoa(r.RegionID), itoa(r.MeanTenths), itoa(r.NormalTenths)}
			}},
		{"members",
			[]string{"member_id", "registered_on"},
			len(d.Members), nil, func(i int) []string {
				r := d.Members[i]
				return []string{itoa(r.ID), date(r.RegisteredOn)}
			}},
	}
}

// WriteSources は、systems の表を、システム × 表 × 月のファイル（見出しの行つきの CSV）にして、store に置く。
// 一覧の表は、表で 1 つ。日付の表は、どのシステムの物でもないので、出さない。
func WriteSources(ctx context.Context, store FileStore, data *Dataset, systems []warehouse.System) error {
	for _, table := range sourceTables(data) {
		meta, err := warehouse.ParseTable(table.name)
		if err != nil {
			return err
		}
		if !slices.Contains(systems, meta.System) {
			continue
		}
		if err := writeTable(ctx, store, meta, table); err != nil {
			return err
		}
	}
	return nil
}

// writeTable は、表を、月ごとに分けて置く。月ごとの表の行は、日付の順に並んでいる（生成の順）。
func writeTable(ctx context.Context, store FileStore, meta warehouse.Table, table sourceTable) error {
	if meta.Whole {
		return writeFile(ctx, store, meta, table, warehouse.Month{}, 0, table.count)
	}
	monthOf := func(i int) string { return table.day(i).Format("2006-01") }
	for from := 0; from < table.count; {
		name := monthOf(from)
		to := from + 1
		for to < table.count && monthOf(to) == name {
			to++
		}
		month, err := warehouse.ParseMonth(name)
		if err != nil {
			return err
		}
		if err := writeFile(ctx, store, meta, table, month, from, to); err != nil {
			return err
		}
		from = to
	}
	return nil
}

// writeFile は、表の from 番目から to 番目の前までの行を、1 つのファイルにして置く。
// 送り状は、データのファイルを置き終えてから置く。
func writeFile(ctx context.Context, store FileStore, meta warehouse.Table, table sourceTable, month warehouse.Month, from, to int) error {
	name := meta.File(month)
	var content bytes.Buffer
	writer := csv.NewWriter(&content)
	if err := writer.Write(table.columns); err != nil {
		return err
	}
	manifest := warehouse.Manifest{Rows: int64(to - from)}
	for i := from; i < to; i++ {
		row := table.row(i)
		if err := writer.Write(row); err != nil {
			return err
		}
		if err := addSums(&manifest, meta.Sums(), table.columns, row); err != nil {
			return fmt.Errorf("%s を作れません: %w", name, err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("%s を作れません: %w", name, err)
	}
	if err := store.Put(ctx, name, content.Bytes()); err != nil {
		return fmt.Errorf("%s を置けません: %w", name, err)
	}

	body, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	manifestName := warehouse.ManifestName(name)
	if err := store.Put(ctx, manifestName, append(body, '\n')); err != nil {
		return fmt.Errorf("%s を置けません: %w", manifestName, err)
	}
	return nil
}

// addSums は、行の、合計を書く列の値を、送り状に足す。ファイルに書く文字から足すので、中身とずれない。
func addSums(manifest *warehouse.Manifest, sums, columns, row []string) error {
	for _, column := range sums {
		value, err := strconv.ParseInt(row[slices.Index(columns, column)], 10, 64)
		if err != nil {
			return err
		}
		if manifest.Sums == nil {
			manifest.Sums = map[string]int64{}
		}
		manifest.Sums[column] += value
	}
	return nil
}
