package http

import (
	"bytes"
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"storechat/internal/access"
	"storechat/internal/chat"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
	"storechat/internal/usage"
)

// PostReportA3 は POST /reports/a3。会話の答えを、A3 横 1 枚のレポートにする（docs/adr/0059-a3-report.md）。
// Accept が application/pdf なら PDF、それ以外は紙の部品（JSON）を返す。AI は呼ばない。
func (h *Handlers) PostReportA3(ctx context.Context, input api.PostReportA3RequestObject) (api.PostReportA3ResponseObject, error) {
	pdf := httpkit.Accepts(ctx, "application/pdf")
	ctx = httpkit.RequestContext(ctx)
	invalid := api.PostReportA3400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}
	// 本文の読み込みは、必須の項目を確かめない。会話の番号がなければ、ゼロの番号になる
	if input.Body == nil || input.Body.ConversationId == (uuid.UUID{}) {
		return invalid, nil
	}
	request := chat.PaperRequest{Conversation: input.Body.ConversationId.String()}
	switch body := input.Body; {
	case body.AnswerId != nil && *body.AnswerId >= 1:
		request.AnswerID = *body.AnswerId
	case body.AnswerId == nil && body.Answer != nil && *body.Answer >= 1:
		request.Answer = *body.Answer
	default:
		return invalid, nil
	}
	if m := input.Body.Measures; m != nil {
		request.Measures = chat.Measures{Action: text(m.Action), Owner: text(m.Owner), Due: text(m.Due), Check: text(m.Check)}
	}
	for _, field := range []string{request.Measures.Action, request.Measures.Owner, request.Measures.Due, request.Measures.Check} {
		if utf8.RuneCountInString(field) > chat.MeasureMaxRunes {
			return invalid, nil
		}
	}

	paper, err := h.chat.Paper(ctx, httpkit.UserID(ctx), request)
	switch {
	case errors.Is(err, chat.ErrNoAnswer):
		return api.PostReportA3404JSONResponse{Code: api.ErrorCodeNotFound, Message: "その答えが見つかりません。"}, nil
	case errors.Is(err, chat.ErrInvalidPaper):
		return invalid, nil
	case errors.Is(err, access.ErrForbidden):
		return api.PostReportA3403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, usage.ErrLimitReached):
		return api.PostReportA3429JSONResponse{Code: api.ErrorCodeTooManyRequests,
			Message: "「選んで質問する」とレポートを今日使える回数を、使い切りました。明日また使えます。"}, nil
	case err != nil:
		return nil, err
	}

	if !pdf {
		return api.PostReportA3200JSONResponse{Body: paperResult(paper)}, nil
	}
	data, err := h.chat.PrintPaper(paper)
	if err != nil {
		return nil, err
	}
	disposition := `attachment; filename="storechat-a3-` + paper.Created.In(japan).Format("2006-01-02") + `.pdf"`
	noStore := "no-store"
	return api.PostReportA3200ApplicationpdfResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: api.PostReportA3200ResponseHeaders{ContentDisposition: &disposition, CacheControl: &noStore},
	}, nil
}

// 保存のファイル名の日付は、日本の日付
var japan = time.FixedZone("JST", 9*60*60)

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// paperResult は、紙の部品を API の型にする。グラフの値のない目盛りには、点を置かない。
func paperResult(paper chat.Paper) api.A3Paper {
	measures := paper.Measures
	result := api.A3Paper{
		Title: paper.Title, Facts: facts(paper.Facts), CreatedAt: paper.Created, Summary: paper.Summary,
		Table: table(paper.Table), Analysis: make([]api.A3Section, len(paper.Analysis)),
		Measures: api.A3Measures{Action: &measures.Action, Owner: &measures.Owner, Due: &measures.Due, Check: &measures.Check},
		Basis:    paper.Basis, Note: paper.Note,
	}
	for i, section := range paper.Analysis {
		result.Analysis[i] = api.A3Section{Title: section.Title, Facts: facts(section.Facts), Table: table(section.Table), Note: optionalText(section.Note)}
	}
	if chart := paper.Chart; chart != nil {
		converted := api.A3Chart{Type: api.A3ChartType(chart.Type), Title: chart.Title, Unit: chart.Unit, Labels: chart.Labels,
			Series: make([]api.A3Series, len(chart.Series))}
		if converted.Labels == nil {
			converted.Labels = []string{}
		}
		for i, series := range chart.Series {
			points := []api.A3Point{}
			for index, value := range series.Values {
				if value != nil {
					points = append(points, api.A3Point{Index: int32(index), Value: *value})
				}
			}
			converted.Series[i] = api.A3Series{Name: series.Name, Points: points, Dashed: series.Dashed}
		}
		result.Chart = &converted
	}
	return result
}

func facts(items []chat.PaperFact) []api.A3Fact {
	converted := make([]api.A3Fact, len(items))
	for i, item := range items {
		converted[i] = api.A3Fact{Term: item.Term, Text: item.Text}
	}
	return converted
}

func table(t chat.PaperTable) api.A3Table {
	converted := api.A3Table{Columns: make([]api.A3Column, len(t.Columns)), Rows: t.Rows, Note: optionalText(t.Note)}
	for i, column := range t.Columns {
		converted.Columns[i] = api.A3Column{Label: column.Label, Numeric: column.Numeric}
	}
	if converted.Rows == nil {
		converted.Rows = [][]string{}
	}
	return converted
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
