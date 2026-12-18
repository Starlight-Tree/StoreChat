package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// 集計のページと Excel の失敗。店長が担当でない店舗を求めたときは 403、指定の誤りは 400、集計がまだないときは 404
type monthlyFailure struct {
	forbidden, invalid, empty bool
}

func classify(err error) (monthlyFailure, bool) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		return monthlyFailure{forbidden: true}, true
	case errors.Is(err, analytics.ErrInvalidQuery):
		return monthlyFailure{invalid: true}, true
	case errors.Is(err, analytics.ErrNoAggregates):
		return monthlyFailure{empty: true}, true
	}
	return monthlyFailure{}, false
}

var noAggregates = api.NoAggregatesJSONResponse{Code: api.ErrorCodeNotFound, Message: "集計がまだありません。"}

func storeParam(id *api.StoreId) *int {
	if id == nil {
		return nil
	}
	store := int(*id)
	return &store
}

// GetMonthlyReport は GET /reports/monthly。
func (h *Handlers) GetMonthlyReport(ctx context.Context, request api.GetMonthlyReportRequestObject) (api.GetMonthlyReportResponseObject, error) {
	month, ok := parseMonth(request.Params.Month)
	if !ok {
		return api.GetMonthlyReport400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	report, err := h.sales.MonthlyReport(httpkit.RequestContext(ctx), month, storeParam(request.Params.StoreId))
	if failure, known := classify(err); known {
		switch {
		case failure.forbidden:
			return api.GetMonthlyReport403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
		case failure.invalid:
			return api.GetMonthlyReport400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
		default:
			return api.GetMonthlyReport404JSONResponse{NoAggregatesJSONResponse: noAggregates}, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return api.GetMonthlyReport200JSONResponse(httpkit.MonthlyResult(report)), nil
}

// 保存するファイルの、型
const excelFilename = `attachment; filename="storechat-monthly-%s-%s.xlsx"`

// GetMonthlyReportExcel は GET /reports/monthly/excel。
func (h *Handlers) GetMonthlyReportExcel(ctx context.Context, request api.GetMonthlyReportExcelRequestObject) (api.GetMonthlyReportExcelResponseObject, error) {
	month, ok := parseMonth(request.Params.Month)
	if !ok {
		return api.GetMonthlyReportExcel400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	report, err := h.sales.MonthlyReport(httpkit.RequestContext(ctx), month, storeParam(request.Params.StoreId))
	if failure, known := classify(err); known {
		switch {
		case failure.forbidden:
			return api.GetMonthlyReportExcel403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
		case failure.invalid:
			return api.GetMonthlyReportExcel400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
		default:
			return api.GetMonthlyReportExcel404JSONResponse{NoAggregatesJSONResponse: noAggregates}, nil
		}
	}
	if err != nil {
		return nil, err
	}
	data, err := monthlyWorkbook(report)
	if err != nil {
		return nil, err
	}
	store := "all"
	if report.Scope != nil {
		store = fmt.Sprint(report.Scope.ID)
	}
	disposition := fmt.Sprintf(excelFilename, report.Month.Format(httpkit.MonthLayout), store)
	return api.GetMonthlyReportExcel200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: api.GetMonthlyReportExcel200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}
