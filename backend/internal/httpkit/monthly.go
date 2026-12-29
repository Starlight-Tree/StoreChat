package httpkit

import (
	"storechat/internal/analytics"
	"storechat/internal/http/api"
)

// MonthlyResult は、集計のページの数を API の形にする。割り算の値は、ここで出す（analytics.Sums）。
func MonthlyResult(report analytics.MonthlyReport) api.MonthlyReport {
	summary := analytics.Summarize(report.Products)
	response := api.MonthlyReport{
		Month:         report.Month.Format(MonthLayout),
		Months:        make([]string, 0, len(report.Months)),
		Period:        Period(report.From, report.To),
		ComparePeriod: Period(report.CompareFrom, report.CompareTo),
		Choices:       make([]api.StoreRef, 0, len(report.Choices)),
		Total:         MonthlyFigures(report.Total),
		Stores:        make([]api.MonthlyStore, 0, len(report.Stores)),
		Regions:       make([]api.MonthlyRegion, 0, len(report.Regions)),
		Trend:         make([]api.MonthlyTrendPoint, 0, len(report.Trend)),
		Hours:         make([]api.MonthlyHour, 0, len(report.Hours)),
		ProductCount:  int32(summary.Products),
		CategoryCount: int32(summary.CategoryCount),
		Classes:       make([]api.MonthlyClass, 0, len(summary.Classes)),
		TopProducts:   make([]api.MonthlyProduct, 0, len(summary.Top)),
		Categories:    make([]api.MonthlyCategory, 0, len(summary.Categories)),
		Stockouts:     make([]api.MonthlyStockout, 0, len(summary.Stockouts)),
	}
	for _, month := range report.Months {
		response.Months = append(response.Months, month.Format(MonthLayout))
	}
	if report.Scope != nil {
		scope := storeRef(*report.Scope)
		response.Scope = &scope
	}
	for _, store := range report.Choices {
		response.Choices = append(response.Choices, storeRef(store))
	}
	for _, store := range report.Stores {
		response.Stores = append(response.Stores, api.MonthlyStore{
			StoreId: int32(store.StoreID), StoreName: store.StoreName, Figures: MonthlyFigures(store.Figures),
			SalesShare: analytics.Ratio(store.Sales, report.Total.Sales),
		})
	}
	for _, region := range report.Regions {
		response.Regions = append(response.Regions, api.MonthlyRegion{
			RegionId: int32(region.RegionID), RegionName: region.RegionName, Figures: MonthlyFigures(region.Figures),
			SalesShare: analytics.Ratio(region.Sales, report.Total.Sales),
		})
	}
	for _, point := range report.Trend {
		response.Trend = append(response.Trend, api.MonthlyTrendPoint{
			Month: point.Month.Format(MonthLayout),
			Sales: point.Sales, SalesLastYear: point.SalesLastYear,
			Customers: point.Customers, CustomersLastYear: point.CustomersLastYear,
			Spend: point.Spend(), SpendLastYear: point.SpendLastYear(),
		})
	}
	for _, hour := range report.Hours {
		response.Hours = append(response.Hours, api.MonthlyHour{Hour: int32(hour.Hour), Sales: hour.Sales})
	}
	var allSales int64
	for _, class := range summary.Classes {
		allSales += class.Sales
	}
	for _, class := range summary.Classes {
		response.Classes = append(response.Classes, api.MonthlyClass{
			Class: api.MonthlyClassClass(class.Class), Products: int32(class.Products), Sales: class.Sales,
			SalesShare: analytics.Ratio(class.Sales, allSales),
		})
	}
	for _, product := range summary.Top {
		response.TopProducts = append(response.TopProducts, api.MonthlyProduct{
			Rank: int32(product.Rank), ProductId: int32(product.ProductID), ProductName: product.ProductName,
			CategoryName: product.CategoryName, Sales: product.Sales, Units: product.Units,
			CumulativeShare: product.CumulativeShare, Class: api.MonthlyProductClass(product.Class),
		})
	}
	for _, category := range summary.Categories {
		response.Categories = append(response.Categories, api.MonthlyCategory{
			CategoryId: int32(category.CategoryID), CategoryName: category.CategoryName, Sales: category.Sales,
			Share: analytics.Ratio(category.Sales, allSales),
		})
	}
	for _, stockout := range summary.Stockouts {
		response.Stockouts = append(response.Stockouts, api.MonthlyStockout{
			ProductId: int32(stockout.ProductID), ProductName: stockout.ProductName, CategoryName: stockout.CategoryName,
			StockoutDays: stockout.Days, ItemDays: stockout.ItemDays,
		})
	}
	return response
}

func storeRef(store analytics.StoreRef) api.StoreRef {
	return api.StoreRef{StoreId: int32(store.ID), StoreName: store.Name}
}

// MonthlyFigures は、ある月の数と、そこから出した割り算の値を API の形にする。
func MonthlyFigures(figures analytics.Figures) api.MonthlyFigures {
	result := api.MonthlyFigures{
		Sales: figures.Sales, Units: figures.Units, Customers: figures.Customers,
		MonthEndStock: figures.MonthEndStock, Received: figures.Received,
		StockoutItemDays: figures.StockoutItemDays, ItemDays: figures.ItemDays,
		Visits: figures.Visits, VisitingMembers: figures.VisitingMembers, RepeatMembers: figures.RepeatMembers, MemberAmount: figures.MemberAmount,
		SalesYoy: figures.SalesGrowth(), CustomersYoy: figures.CustomersGrowth(), SpendYoy: figures.SpendGrowth(),
		Spend: figures.SpendPerCustomer(), StockoutRate: figures.StockoutRate(), Turnover: figures.Turnover(),
		RepeatRate: figures.RepeatRate(), AmountPerVisit: figures.AmountPerVisit(), MemberShare: figures.MemberShare(),
	}
	if last := figures.LastYear; last != nil {
		result.SalesLastYear, result.CustomersLastYear, result.SpendLastYear = &last.Sales, &last.Customers, last.SpendPerCustomer()
	}
	return result
}
