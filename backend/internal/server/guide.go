package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/api"
	"storechat/internal/chat"
)

// GetCatalog は GET /catalog。
func (h *handlers) GetCatalog(c *gin.Context) {
	catalog, err := h.sales.Catalog(c.Request.Context())
	if err != nil {
		internalError(c, err)
		return
	}
	response := api.Catalog{
		DataPeriod: period(catalog.From, catalog.To),
		Stores:     make([]api.Store, len(catalog.Stores)),
		Categories: make([]api.Category, len(catalog.Categories)),
		Products:   make([]api.CatalogProduct, len(catalog.Products)),
	}
	for i, store := range catalog.Stores {
		response.Stores[i] = api.Store{StoreId: int32(store.ID), StoreName: store.Name}
	}
	for i, category := range catalog.Categories {
		response.Categories[i] = api.Category{CategoryId: int32(category.ID), CategoryName: category.Name}
	}
	for i, product := range catalog.Products {
		response.Products[i] = api.CatalogProduct{
			ProductId: int32(product.ID), ProductName: product.Name, CategoryId: int32(product.CategoryID)}
	}
	c.JSON(http.StatusOK, response)
}

// PostGuide は POST /guide。AI は呼ばず、利用上限に数えない（ADR-0019）。
func (h *handlers) PostGuide(c *gin.Context) {
	var body api.GuideRequest
	if !readJSON(c, &body) {
		badRequest(c)
		return
	}
	request := guideRequest(body)

	// 会話の番号がなければ、新しい会話にする
	conversation := uuid.New()
	if body.ConversationId != nil {
		conversation = *body.ConversationId
	}
	reply, err := h.chat.Guide(c.Request.Context(), c.GetInt(userIDKey), conversation.String(), request)
	switch {
	case errors.Is(err, chat.ErrInvalidGuide):
		badRequest(c)
		return
	case errors.Is(err, access.ErrForbidden):
		forbidden(c)
		return
	case errors.Is(err, chat.ErrGuideNotFound):
		fail(c, http.StatusNotFound, api.ErrorCodeNotFound, "商品か、その予測が見つかりません。")
		return
	case err != nil:
		internalError(c, err)
		return
	}
	h.respond(c, conversation, reply)
}

// guideRequest は、API の本文を、ガイドの条件にする。値の検査は、chat.Service.Guide がする。
func guideRequest(body api.GuideRequest) chat.GuideRequest {
	request := chat.GuideRequest{Topic: chat.GuideTopic(body.Topic)}
	if body.GroupBy != nil {
		for _, dimension := range *body.GroupBy {
			request.GroupBy = append(request.GroupBy, analytics.Dimension(dimension))
		}
	}
	if body.Compare != nil {
		request.Compare = analytics.Comparison(*body.Compare)
	}
	if body.Period != nil {
		request.Period = analytics.RelativePeriod(*body.Period)
	}
	if body.Month != nil {
		request.Month = *body.Month
	}
	if body.N != nil {
		request.N = int(*body.N)
	}
	if body.ProductId != nil {
		request.ProductID = int(*body.ProductId)
	}
	if body.StoreId != nil {
		id := int(*body.StoreId)
		request.StoreID = &id
	}
	if body.Days != nil {
		request.Days = int(*body.Days)
	}
	return request
}
