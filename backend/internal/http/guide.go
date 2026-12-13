package http

import (
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/chat"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// GetCatalog は GET /catalog。
func (h *handlers) GetCatalog(c *gin.Context) {
	catalog, err := h.sales.Catalog(c.Request.Context())
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	response := api.Catalog{
		DataPeriod: httpkit.Period(catalog.From, catalog.To),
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
	// 店長には、担当の店舗の番号を返す。画面は、これで店長かどうかを決める（ADR-0019）
	if id := access.StoreID(c.Request.Context()); id != nil {
		assigned := int32(*id)
		response.AssignedStoreId = &assigned
	}
	c.JSON(http.StatusOK, response)
}

// PostGuide は POST /guide。AI は呼ばず、利用上限に数えない（ADR-0019）。
func (h *handlers) PostGuide(c *gin.Context) {
	var body api.GuideRequest
	if !httpkit.ReadJSON(c, &body) {
		httpkit.BadRequest(c)
		return
	}
	request := guideRequest(body)
	var steps []api.GuideStep
	if body.Steps != nil {
		steps = *body.Steps
	}
	if !validSteps(steps) {
		httpkit.BadRequest(c)
		return
	}

	// 会話の番号がなければ、新しい会話にする
	conversation := uuid.New()
	if body.ConversationId != nil {
		conversation = *body.ConversationId
	}
	reply, err := h.chat.Guide(c.Request.Context(), httpkit.UserID(c), conversation.String(), request)
	switch {
	case errors.Is(err, chat.ErrInvalidGuide):
		httpkit.BadRequest(c)
		return
	case errors.Is(err, access.ErrForbidden):
		httpkit.Forbidden(c)
		return
	case errors.Is(err, chat.ErrGuideNotFound):
		httpkit.Fail(c, http.StatusNotFound, api.ErrorCodeNotFound, "商品か、その予測が見つかりません。")
		return
	case err != nil:
		httpkit.InternalError(c, err)
		return
	}
	if len(steps) > 0 && reply.LogID != 0 {
		h.keepSteps(c.Request.Context(), reply.LogID, steps)
	}
	h.respond(c, conversation, reply)
}

// 会話に残す行の上限（ADR-0019）。画面が送った文をそのまま残すので、大きさだけを守る。
const (
	maxGuideSteps    = 30
	maxGuideStepText = 100
)

// validSteps は、会話に残す行が、組の数と文の長さの上限に収まっているか。文字数は、バイトでなく文字で数える。
func validSteps(steps []api.GuideStep) bool {
	if len(steps) > maxGuideSteps {
		return false
	}
	for _, step := range steps {
		for _, text := range []string{step.Prompt, step.Answer} {
			if n := utf8.RuneCountInString(text); n < 1 || n > maxGuideStepText {
				return false
			}
		}
	}
	return true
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
