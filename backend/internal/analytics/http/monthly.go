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
	switch {
	case errors.Is(err, access.ErrForbidden): // 店長が、担当でない店舗を求めた
		return api.GetMonthlyReport403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrInvalidQuery):
		return api.GetMonthlyReport400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	case errors.Is(err, analytics.ErrNoAggregates):
		return api.GetMonthlyReport404JSONResponse{NoAggregatesJSONResponse: noAggregates}, nil
	case err != nil:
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
	switch {
	case errors.Is(err, access.ErrForbidden): // 店長が、担当でない店舗を求めた
		return api.GetMonthlyReportExcel403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrInvalidQuery):
		return api.GetMonthlyReportExcel400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	case errors.Is(err, analytics.ErrNoAggregates):
		return api.GetMonthlyReportExcel404JSONResponse{NoAggregatesJSONResponse: noAggregates}, nil
	case err != nil:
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
