package httpkit

import (
	"math"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/analytics"
	"storechat/internal/forecast"
	"storechat/internal/http/api"
)

// 集計・予測の結果を、API の型にする。機能の入口と、質問の答えの両方が使う。

// MonthLayout は、API の月の書き方（例 2026-11）。
const MonthLayout = "2006-01"

// Period は、期間を API の形にする。
func Period(from, to time.Time) api.Period {
	return api.Period{From: openapi_types.Date{Time: from}, To: openapi_types.Date{Time: to}}
}

// SalesResult は、集計の結果を API の形にする。
func SalesResult(result analytics.Result) api.SalesResult {
	response := api.SalesResult{
		Kind:   api.SalesResultKindSales,
		Metric: api.SalesAmount,
		Period: Period(result.From, result.To),
		Rows:   make([]api.SalesRow, 0, len(result.Rows)),
	}
	if result.Compare != "" {
		comparison, compared := api.Comparison(result.Compare), Period(result.CompareFrom, result.CompareTo)
		response.Compare, response.ComparePeriod = &comparison, &compared
	}
	if filter := result.Filter; filter != nil {
		shown := api.ProductFilter{Label: filter.Label(), Products: make([]api.Product, len(filter.Products))}
		if filter.Word != "" {
			shown.Word = &filter.Word
		}
		for i, product := range filter.Products {
			shown.Products[i] = api.Product{ProductId: int32(product.ID), ProductName: product.Name}
		}
		response.ProductFilter = &shown
	}
	for _, dimension := range result.GroupBy {
		response.GroupBy = append(response.GroupBy, api.SalesDimension(dimension))
	}
	for _, row := range result.Rows {
		out := api.SalesRow{SalesAmount: row.SalesAmount, CompareAmount: row.CompareAmount, Ratio: row.Ratio}
		if row.Hour != 0 {
			hour := int32(row.Hour)
			out.Hour = &hour
		}
		if row.Month != "" {
			out.Month = &row.Month
		}
		if row.StoreID != 0 {
			id := int32(row.StoreID)
			out.StoreId = &id
			out.StoreName = &row.StoreName
		}
		if row.RegionID != 0 {
			id := int32(row.RegionID)
			out.RegionId = &id
			out.RegionName = &row.RegionName
		}
		if row.CategoryID != 0 {
			id := int32(row.CategoryID)
			out.CategoryId = &id
			out.CategoryName = &row.CategoryName
		}
		if row.ProductID != 0 {
			id := int32(row.ProductID)
			out.ProductId = &id
			out.ProductName = &row.ProductName
		}
		response.Rows = append(response.Rows, out)
	}
	return response
}

// RankingResult は、売れ筋と死に筋を API の形にする。
func RankingResult(ranking analytics.Ranking) api.RankingResult {
	products := func(ranked []analytics.RankedProduct) []api.RankedProduct {
		out := make([]api.RankedProduct, 0, len(ranked))
		for _, product := range ranked {
			out = append(out, api.RankedProduct{
				ProductId: int32(product.ProductID), ProductName: product.ProductName, SalesAmount: product.SalesAmount,
			})
		}
		return out
	}
	return api.RankingResult{
		Kind:   api.Ranking,
		Period: Period(ranking.From, ranking.To),
		Top:    products(ranking.Top),
		Bottom: products(ranking.Bottom),
	}
}

// InventoryResult は、在庫の指標を API の形にする。
func InventoryResult(report analytics.InventoryReport) api.InventoryResult {
	result := api.InventoryResult{Kind: api.Inventory, Month: report.Month.Format(MonthLayout), Rows: []api.InventoryRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.InventoryRow{
			StoreId: int32(row.StoreID), StoreName: row.StoreName, UnitsSold: row.UnitsSold,
			AvgStock: row.AvgStock, Turnover: row.Turnover, SellThrough: row.SellThrough,
		})
	}
	return result
}

// StockoutResult は、欠品の多い商品を API の形にする。
func StockoutResult(report analytics.StockoutReport) api.StockoutResult {
	result := api.StockoutResult{Kind: api.Stockouts, Month: report.Month.Format(MonthLayout), Rows: []api.StockoutRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.StockoutRow{
			ProductId: int32(row.ProductID), ProductName: row.ProductName, StockoutDays: int32(row.Days),
		})
	}
	return result
}

// OutlookResult は、欠品の見込みを API の形にする。
func OutlookResult(report analytics.OutlookReport) api.StockOutlookResult {
	result := api.StockOutlookResult{AsOf: openapi_types.Date{Time: report.AsOf}, StockThrough: optionalDay(report.StockThrough), Total: int32(report.Total), Rows: []api.StockOutlookRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.StockOutlookRow{
			StoreId: int32(row.StoreID), StoreName: row.StoreName, ProductId: int32(row.ProductID), ProductName: row.ProductName,
			Stock: int32(row.Stock), NextDelivery: openapi_types.Date{Time: row.NextDelivery}, ExpectedUnits: row.ExpectedUnits,
			Shortage: int32(row.Shortage), RunsOutOn: openapi_types.Date{Time: row.RunsOutOn},
		})
	}
	return result
}

// ReorderResult は、発注点を API の形にする。並びは、空でも null にしない。
func ReorderResult(report analytics.ReorderReport) api.StockReorderResult {
	result := api.StockReorderResult{AsOf: openapi_types.Date{Time: report.AsOf}, StockThrough: optionalDay(report.StockThrough), Total: int32(report.Total),
		OutOfStock: int32(report.OutOfStock), HighRisk: int32(report.HighRisk),
		MediumRisk: int32(report.MediumRisk), LowRisk: int32(report.LowRisk),
		Rows: reorderRows(report.Rows), TopRisk: []api.StockReorderRow{}, TopOut: reorderRows(report.TopOut)}
	for _, item := range report.TopRisk {
		row := reorderRow(item.ReorderRow)
		row.OrderBy = &openapi_types.Date{Time: item.OrderBy}
		result.TopRisk = append(result.TopRisk, row)
	}
	return result
}

func reorderRows(rows []analytics.ReorderRow) []api.StockReorderRow {
	list := make([]api.StockReorderRow, len(rows))
	for i, row := range rows {
		list[i] = reorderRow(row)
	}
	return list
}

func reorderRow(row analytics.ReorderRow) api.StockReorderRow {
	return api.StockReorderRow{
		StoreId: int32(row.StoreID), StoreName: row.StoreName, ProductId: int32(row.ProductID), ProductName: row.ProductName,
		Stock: int32(row.Stock), OnOrder: int32(row.OnOrder), ReorderPoint: row.ReorderPoint, Shortfall: int32(row.Shortfall),
		NextDelivery: openapi_types.Date{Time: row.NextDelivery}, NextOrderableDelivery: openapi_types.Date{Time: row.NextOrderableDelivery},
		StockoutExpected: row.StockoutExpected, LostSales: int32(row.LostSales),
		StockHistory: stockHistory(row.History), ForecastDaily: append([]float64{}, row.Forecast...),
		ArrivalsDaily: stockHistory(row.Arrivals), ReorderPointDaily: append([]float64{}, row.ReorderPoints...),
		StockoutRisk: row.StockoutRisk, RiskTier: api.StockoutRiskTier(row.RiskTier), RiskFrom: optionalDay(row.RiskFrom),
	}
}

// EventResult は、行事の発注の期限を API の形にする（docs/adr/0079-event-order-deadline.md）。
func EventResult(report analytics.EventReport) api.EventDeadlineResult {
	result := api.EventDeadlineResult{Kind: api.EventDeadlines, AsOf: openapi_types.Date{Time: report.AsOf}, StockThrough: optionalDay(report.StockThrough), Rows: []api.EventDeadlineRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.EventDeadlineRow{
			EventName: row.EventName, EventDate: openapi_types.Date{Time: row.EventDate},
			StoreId: int32(row.StoreID), StoreName: row.StoreName, ProductId: int32(row.ProductID), ProductName: row.ProductName,
			Delivery: openapi_types.Date{Time: row.Delivery}, OrderBy: openapi_types.Date{Time: row.OrderBy},
			DaysLeft: int32(row.DaysLeft), Overdue: row.Overdue,
			Needed: row.Needed, Stock: int32(row.Stock), OnOrder: int32(row.OnOrder), Shortfall: int32(row.Shortfall),
		})
	}
	return result
}

// ChangeResult は、売上が動いた理由を API の形にする（docs/adr/0080-why-sales-changed.md）。
func ChangeResult(change analytics.SalesChange) api.SalesChangeResult {
	result := api.SalesChangeResult{
		Kind: api.SalesChange, Compare: api.Comparison(change.Compare),
		Period: Period(change.From, change.To), ComparePeriod: Period(change.CompareFrom, change.CompareTo),
		Sales:      api.ChangeAmount{Now: change.Now.Sales, Before: change.Before.Sales},
		Categories: changeParts(change.Categories),
	}
	if change.StoreName != "" {
		result.StoreName = &change.StoreName
	}
	if change.Split != nil {
		result.Customers = &api.ChangeCause{Now: float64(change.Now.Customers), Before: float64(change.Before.Customers), Effect: change.Split.Customers}
		result.Spend = &api.ChangeCause{Now: change.Now.Spend(), Before: change.Before.Spend(), Effect: change.Split.Spend}
	}
	if change.Stores != nil {
		stores := changeParts(change.Stores)
		result.Stores, result.StoresShare = &stores, analytics.ShareOf(change.Stores, change.Diff())
	}
	if change.Calendar != nil {
		calendar := api.ChangeCalendar{Effect: change.Calendar.Effect}
		for _, day := range change.Calendar.Days {
			calendar.Days = append(calendar.Days, struct {
				Before int32                      `json:"before"`
				Kind   api.ChangeCalendarDaysKind `json:"kind"`
				Now    int32                      `json:"now"`
			}{int32(day.Before), api.ChangeCalendarDaysKind(day.Kind), int32(day.Now)})
		}
		result.Calendar = &calendar
	}
	result.StockoutRate, result.MeanTemp = changeShift(change.StockoutRate), changeShift(change.MeanTemp)
	return result
}

// StockoutRiskResult は、欠品リスクが高い商品を API の形にする。入れるのは、答えの切り口の欄だけ（docs/adr/0081-ask-about-stockout-risk.md）。
func StockoutRiskResult(report analytics.StockoutRiskReport) api.StockoutRiskResult {
	result := api.StockoutRiskResult{Kind: api.StockoutRisk, View: api.StockoutRiskResultView(report.View),
		AsOf: openapi_types.Date{Time: report.AsOf}, Total: int32(len(report.Items))}
	if report.StoreName != "" {
		result.StoreName = &report.StoreName
	}
	switch report.View {
	case analytics.ByReason:
		reasons := []api.StockoutRiskReason{}
		for _, reason := range report.Reasons() {
			reasons = append(reasons, api.StockoutRiskReason{Reason: api.StockoutReason(reason.Reason), Count: int32(reason.Count), Example: stockoutItem(reason.Example)})
		}
		// 最初の画面で名指しした 3 件の理由を、1 件ずつ（docs/adr/0084-verified-questions.md）
		top := []api.StockoutRiskTopReason{}
		for _, item := range report.Items[:min(len(report.Items), analytics.TopRows)] {
			top = append(top, api.StockoutRiskTopReason{Reason: api.StockoutReason(item.Reason), Item: stockoutItem(item)})
		}
		result.Reasons, result.TopReasons = &reasons, &top
	case analytics.ByStore:
		stores := []api.StockoutRiskStore{}
		for _, store := range report.Stores() {
			stores = append(stores, api.StockoutRiskStore{StoreId: int32(store.ID), StoreName: store.Name, Count: int32(store.Count), LostSales: int32(store.LostSales)})
		}
		result.Stores = &stores
	case analytics.ByDeadline:
		deadlines := []api.StockoutRiskDeadline{}
		for _, found := range report.Deadlines() {
			deadline := api.StockoutRiskDeadline{OrderBy: openapi_types.Date{Time: found.OrderBy}, Count: int32(found.Count), LostSales: int32(found.LostSales)}
			for _, day := range found.Deliveries {
				deadline.Deliveries = append(deadline.Deliveries, openapi_types.Date{Time: day})
			}
			for _, category := range found.Categories {
				deadline.Categories = append(deadline.Categories, api.StockoutRiskCategory{Name: category.Name, Count: int32(category.Count)})
			}
			deadlines = append(deadlines, deadline)
		}
		result.Deadlines = &deadlines
	default:
		items := []api.StockoutRiskItem{}
		for _, item := range report.Items[:min(len(report.Items), analytics.StockoutRows)] {
			items = append(items, stockoutItem(item))
		}
		result.Items = &items
	}
	return result
}

func stockoutItem(item analytics.StockoutItem) api.StockoutRiskItem {
	expected := 0.0
	for _, units := range item.Forecast {
		expected += units
	}
	out := api.StockoutRiskItem{
		StoreId: int32(item.StoreID), StoreName: item.StoreName, ProductId: int32(item.ProductID), ProductName: item.ProductName,
		Stock: int32(item.Stock), OnOrder: int32(item.OnOrder), ExpectedUnits: math.Round(expected*10) / 10,
		Until:        openapi_types.Date{Time: item.NextOrderableDelivery.AddDate(0, 0, -1)},
		StockoutRisk: item.StockoutRisk, RiskFrom: openapi_types.Date{Time: item.RiskFrom}, LostSales: int32(item.LostSales),
		MissedUnits: int32(item.MissedUnits), WeekUnits: item.WeekUnits, UsualUnits: item.UsualUnits,
	}
	if !item.MissedOn.IsZero() {
		out.MissedOn = &openapi_types.Date{Time: item.MissedOn}
	}
	if day := item.RunsOutOn(); !day.IsZero() {
		out.RunsOutOn = &openapi_types.Date{Time: day}
	}
	// 届く予定の最初の日。日ごとの届く数は、在庫の日の翌日から、次に発注できる入庫の前の日まで
	if i := slices.IndexFunc(item.Arrivals, func(units int) bool { return units > 0 }); i >= 0 {
		out.ArrivesOn = &openapi_types.Date{Time: item.NextOrderableDelivery.AddDate(0, 0, i-len(item.Arrivals))}
	}
	return out
}

func changeParts(parts []analytics.ChangePart) []api.ChangePart {
	list := make([]api.ChangePart, len(parts))
	for i, part := range parts {
		list[i] = api.ChangePart{Name: part.Name, Now: part.Now, Before: part.Before}
	}
	return list
}

func changeShift(shift *analytics.Shift) *api.ChangeShift {
	if shift == nil {
		return nil
	}
	return &api.ChangeShift{Now: shift.Now, Before: shift.Before, Moved: shift.Moved}
}

// TrendResult は、店舗 × 商品の在庫の推移を API の形にする（docs/adr/0065-stock-trend.md）。並びは、空でも null にしない。
func TrendResult(trend analytics.StockTrend) api.StockTrendResult {
	result := api.StockTrendResult{
		AsOf: openapi_types.Date{Time: trend.AsOf}, StockThrough: optionalDay(trend.StockThrough), StoreId: int32(trend.StoreID), StoreName: trend.StoreName,
		ProductId: int32(trend.ProductID), ProductName: trend.ProductName, Stock: int32(trend.Stock), OnOrder: int32(trend.OnOrder),
		NextDelivery: openapi_types.Date{Time: trend.NextDelivery}, NextOrderableDelivery: openapi_types.Date{Time: trend.NextOrderableDelivery},
		ReorderPoint: trend.ReorderPoint, BelowReorderPoint: trend.Below,
		Shortfall: int32(trend.Shortfall), StockoutExpected: trend.StockoutExpected, LostSales: int32(trend.LostSales),
		History: []api.StockTrendDay{}, ForecastDaily: append([]float64{}, trend.Forecast...),
		ArrivalsDaily: stockHistory(trend.Arrivals), ReorderPointDaily: append([]float64{}, trend.ReorderPoints...),
		StockoutRisk: trend.StockoutRisk, RiskTier: api.StockoutRiskTier(trend.RiskTier), RiskFrom: optionalDay(trend.RiskFrom),
	}
	for _, day := range trend.History {
		result.History = append(result.History, api.StockTrendDay{Day: openapi_types.Date{Time: day.Day}, Stock: int32(day.Stock), Received: int32(day.Received), Sold: int32(day.Sold)})
	}
	if len(trend.OrderDays) > 0 {
		days := make([]api.StockTrendOrderDay, 0, len(trend.OrderDays))
		for _, day := range trend.OrderDays {
			days = append(days, api.StockTrendOrderDay{
				Day: openapi_types.Date{Time: day.Day}, NextOrderDay: openapi_types.Date{Time: day.NextOrderDay},
				ReorderPoint: day.ReorderPoint, ReorderLine: day.ReorderLine, SafetyStock: day.SafetyStock, StockWithOnOrder: int32(day.StockWithOnOrder),
			})
		}
		result.OrderDays = &days
	}
	return result
}

// optionalDay は、無いことがある日付（欠品のおそれが出る日・在庫の最後の日）を API の形にする。ゼロの日付は nil。
func optionalDay(day time.Time) *openapi_types.Date {
	if day.IsZero() {
		return nil
	}
	return &openapi_types.Date{Time: day}
}

// stockHistory は、日ごとの在庫を API の形（int32 の並び。空でも null にしない）にする。
func stockHistory(days []int) []int32 {
	history := make([]int32, 0, len(days))
	for _, stock := range days {
		history = append(history, int32(stock))
	}
	return history
}

// SpendResult は、客数と客単価を API の形にする。
func SpendResult(report analytics.SpendReport) api.SpendResult {
	result := api.SpendResult{Kind: api.SpendResultKindSpend, Month: report.Month.Format(MonthLayout), Rows: []api.SpendRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.SpendRow{
			StoreId: int32(row.StoreID), StoreName: row.StoreName, Customers: row.Customers,
			SalesAmount: row.SalesAmount, AvgSpend: row.AvgSpend,
		})
	}
	return result
}

// RepeatResult は、リピート率を API の形にする。
func RepeatResult(report analytics.RepeatReport) api.RepeatResult {
	result := api.RepeatResult{Kind: api.RepeatResultKindRepeat, Month: report.Month.Format(MonthLayout), Rows: []api.RepeatRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.RepeatRow{
			RegionId: int32(row.RegionID), RegionName: row.RegionName,
			VisitingMembers: int32(row.VisitingMembers), RepeatMembers: int32(row.RepeatMembers), RepeatRate: row.Rate,
		})
	}
	return result
}

// ForecastResult は、商品の予測を API の形にする。
func ForecastResult(result forecast.Forecast) api.ForecastResult {
	response := api.ForecastResult{
		Kind:         api.Forecast,
		Product:      api.Product{ProductId: int32(result.Product.ID), ProductName: result.Product.Name},
		HorizonDays:  len(result.Predictions),
		Method:       result.Method,
		TrainedUntil: openapi_types.Date{Time: result.TrainedUntil},
		Actuals:      make([]api.DailyUnits, 0, len(result.Actuals)),
		Forecasts:    make([]api.DailyForecast, 0, len(result.Predictions)),
	}
	if result.Store != nil {
		response.Store = &api.Store{StoreId: int32(result.Store.ID), StoreName: result.Store.Name}
	}
	for _, day := range result.Actuals {
		response.Actuals = append(response.Actuals, api.DailyUnits{Date: openapi_types.Date{Time: day.Date}, Units: day.Units})
	}
	for _, day := range result.Predictions {
		response.Forecasts = append(response.Forecasts,
			api.DailyForecast{Date: openapi_types.Date{Time: day.Date}, PredictedUnits: day.Units})
	}
	if result.Accuracy != nil {
		accuracy := forecastAccuracy(*result.Accuracy)
		response.Accuracy = &accuracy
	}
	return response
}

func forecastAccuracy(accuracy forecast.Accuracy) api.ForecastAccuracy {
	return api.ForecastAccuracy{
		Metric:        api.Rmsse,
		Score:         accuracy.Score,
		BaselineScore: accuracy.BaselineScore,
		Period:        Period(accuracy.From, accuracy.To),
	}
}

// AccuracyResult は、全部の商品の当たり具合を API の形にする。
func AccuracyResult(summary forecast.Summary) api.ForecastAccuracyResult {
	return api.ForecastAccuracyResult{
		Kind:           api.ForecastAccuracyResultKindForecastAccuracy,
		Method:         summary.Method,
		Accuracy:       forecastAccuracy(summary.Accuracy),
		Products:       int32(summary.Products),
		BetterProducts: int32(summary.Better),
	}
}
