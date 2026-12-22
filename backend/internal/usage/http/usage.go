// Package http は、利用の合計の入口（GET /usage/daily）。docs/adr/0051-role-pages.md、docs/adr/0033-feature-entrances.md。
// 本部だけが使える操作で、役割の確認は、API 仕様の security を読む組み立て（internal/http）がする。
package http

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/http/api"
	"storechat/internal/httpkit"
	"storechat/internal/usage"
)

// Totals は、全員の合計の利用。入口が使う操作だけを、使う側のここで宣言する。
type Totals interface {
	Totals(ctx context.Context) (usage.Totals, error)
}

// Handlers は、利用の合計の入口。
type Handlers struct{ totals Totals }

// New は、利用の合計の入口を作る。
func New(totals Totals) *Handlers { return &Handlers{totals: totals} }

// GetUsageDaily は GET /usage/daily。
func (h *Handlers) GetUsageDaily(ctx context.Context, _ api.GetUsageDailyRequestObject) (api.GetUsageDailyResponseObject, error) {
	totals, err := h.totals.Totals(httpkit.RequestContext(ctx))
	if err != nil {
		return nil, err
	}
	days := make([]api.UsageDay, 0, len(totals.Days))
	for _, day := range totals.Days {
		days = append(days, api.UsageDay{
			Day: openapi_types.Date{Time: day.Date}, Users: int32(day.Users), Answered: int32(day.Answered),
			Clarified: int32(day.Clarified), Refused: int32(day.Refused), Failed: int32(day.Failed),
			GuideAnswers: int32(day.GuideAnswers), CostYen: day.CostYen,
		})
	}
	return api.GetUsageDaily200JSONResponse{
		Today: api.UsageToday{CostYen: totals.Today.CostYen, CostLimitYen: totals.Today.CostLimitYen,
			GuideAnswers: int32(totals.Today.GuideAnswers), GuideLimit: int32(totals.Today.GuideLimit)},
		Days: days,
	}, nil
}
