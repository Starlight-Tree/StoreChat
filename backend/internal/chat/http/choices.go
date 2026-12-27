package http

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/chat"
	"storechat/internal/http/api"
)

// productChoices は、商品の候補を API の形にする（docs/adr/0071-product-sales.md）。なければ nil。
func productChoices(choices *chat.Choices) *api.ProductChoices {
	if choices == nil {
		return nil
	}
	response := api.ProductChoices{Title: choices.Title, AmountLabel: choices.AmountLabel, More: int32(choices.More),
		Items: make([]api.ProductChoice, len(choices.Items))}
	for i, item := range choices.Items {
		response.Items[i] = api.ProductChoice{Label: item.Label, SalesAmount: item.SalesAmount, Question: item.Question,
			Request: choiceRequest(item.Request)}
		if item.Total {
			response.Items[i].Total = &item.Total
		}
	}
	return &response
}

// choiceRequest は、候補の条件を、画面がそのまま POST /guide へ送れる形にする。候補に使う種類（売上・予測）の項目だけ。
func choiceRequest(r chat.GuideRequest) api.GuideRequest {
	request := api.GuideRequest{Topic: api.GuideTopic(r.Topic), ProductWord: &r.ProductWord}
	if r.Remember {
		request.Remember = &r.Remember
	}
	if r.Topic == chat.GuideForecast {
		product, days := int32(r.ProductID), int32(r.Days)
		request.ProductId, request.Days = &product, &days
		if r.StoreID != nil {
			store := int32(*r.StoreID)
			request.StoreId = &store
		}
		return request
	}
	groupBy := make([]api.SalesDimension, len(r.GroupBy))
	for i, dimension := range r.GroupBy {
		groupBy[i] = api.SalesDimension(dimension)
	}
	ids := make([]int32, len(r.ProductIDs))
	for i, id := range r.ProductIDs {
		ids[i] = int32(id)
	}
	request.GroupBy, request.ProductIds = &groupBy, &ids
	if r.Compare != "" {
		compare := api.Comparison(r.Compare)
		request.Compare = &compare
	}
	if r.DefaultCompare {
		request.DefaultCompare = &r.DefaultCompare
	}
	if r.Period != "" {
		period := api.GuidePeriod(r.Period)
		request.Period = &period
	}
	if r.From != nil && r.To != nil {
		request.From, request.To = &openapi_types.Date{Time: *r.From}, &openapi_types.Date{Time: *r.To}
	}
	return request
}
