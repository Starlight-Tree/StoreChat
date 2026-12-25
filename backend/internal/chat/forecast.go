package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/forecast"
)

// 予測の道具の名前
const (
	ToolForecast = "get_forecast"
	ToolAccuracy = "get_forecast_accuracy"
)

const ReasonTooFar = "forecast_too_far"

const whichForecast = "どの商品の予測を見ますか？ 商品の名前を入れて聞いてください。"

// Forecasts は、予測を読む。
type Forecasts interface {
	Get(ctx context.Context, query forecast.Query) (forecast.Forecast, error)
	Summary(ctx context.Context) (forecast.Summary, error)
}

func noData(message string) Reply { return Reply{Outcome: RefusedNoData, Message: message} }

func (s *Service) answerForecast(ctx context.Context, raw json.RawMessage, data DataPeriod) (Reply, error) {
	var input struct {
		Product string `json:"product"`
		Store   string `json:"store"`
		Days    *int   `json:"days"`
	}
	if s.forecasts == nil || !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	query := forecast.Query{HorizonDays: forecast.MaxHorizon}
	if input.Days != nil {
		query.HorizonDays = *input.Days
	}
	if query.HorizonDays > forecast.MaxHorizon {
		return refusalFor(ReasonTooFar), nil
	}
	if query.HorizonDays < 1 {
		return unsupported(), nil
	}
	if strings.TrimSpace(input.Product) == "" {
		return Reply{Outcome: Clarify, Message: whichForecast}, nil
	}

	products, err := s.sales.Products(ctx)
	if err != nil {
		return Reply{}, err
	}
	found := matchProducts(products, input.Product)
	if len(found.products) == 0 {
		return noData("予測は商品ごとです。その名前の商品は見つかりません。「牛乳の予測は？」のように聞いてください。"), nil
	}

	store := ""
	if own, limited := access.Limited(ctx); limited {
		store = own.Name
	}
	if strings.TrimSpace(input.Store) != "" {
		stores, err := s.findStores(ctx, input.Store)
		if err != nil {
			return Reply{}, err
		}
		if len(stores) != 1 {
			return noData("その名前の店舗は見つかりません。"), nil
		}
		query.StoreID, store = &stores[0].ID, stores[0].Name
	}

	query.ProductID = found.single()
	request := GuideRequest{Topic: GuideForecast, StoreID: query.StoreID, Days: query.HorizonDays, ProductWord: found.word}
	choices, err := s.forecastChoices(ctx, found, query.ProductID, request, store, data)
	if err != nil {
		return Reply{}, err
	}
	if query.ProductID == 0 {
		names := make([]string, len(found.products))
		for i, product := range found.products {
			names[i] = product.Name
		}
		return Reply{Outcome: Clarify, Message: whichProduct(names), Choices: choices}, nil
	}

	result, err := s.forecasts.Get(ctx, query)
	if errors.Is(err, access.ErrForbidden) {
		return otherStore(), nil
	}
	if errors.Is(err, forecast.ErrNotFound) {
		name := found.products[slices.IndexFunc(found.products, func(p analytics.CatalogProduct) bool { return p.ID == query.ProductID })].Name
		return noData(spaced(name) + "の予測は、まだありません。"), nil
	}
	if err != nil {
		return Reply{}, err
	}
	reply := forecastReply(result, query.HorizonDays)
	reply.Note, reply.Choices = found.exactNote(), choices
	return reply, nil
}

// forecastSubject は、予測の対象の呼び名（店舗があれば「新宿店の牛乳 1L」）。
func forecastSubject(result forecast.Forecast) string {
	if result.Store != nil {
		return result.Store.Name + "の" + result.Product.Name
	}
	return result.Product.Name
}

// forecastReply は、予測の答え。チャットとガイドで同じ。
func forecastReply(result forecast.Forecast, days int) Reply {
	message := fmt.Sprintf("%sの、%d 日先までの販売数の予測です。", spaced(forecastSubject(result)), days)
	return Reply{Outcome: Answered, Message: message, Report: result}
}

// spaced は、半角で終わる名前（「牛乳 1L」）の後ろに空白を足す。
func spaced(name string) string {
	if last, _ := utf8.DecodeLastRuneInString(name); last < utf8.RuneSelf {
		return name + " "
	}
	return name
}

// findStores は、名前に当てはまる店舗を返す。名前がちょうど合うものがあれば、それだけにする。
func (s *Service) findStores(ctx context.Context, name string) ([]analytics.Entity, error) {
	matches, err := s.sales.Find(ctx, name)
	if err != nil {
		return nil, err
	}
	var found []analytics.Entity
	for _, match := range matches {
		if match.Kind != analytics.StoreEntity {
			continue
		}
		if match.Name == strings.TrimSpace(name) {
			return []analytics.Entity{match}, nil
		}
		found = append(found, match)
	}
	return found, nil
}

func (s *Service) answerAccuracy(ctx context.Context, raw json.RawMessage) (Reply, error) {
	if s.forecasts == nil || !decodeStrict(raw, &struct{}{}) {
		return unsupported(), nil
	}
	summary, err := s.forecasts.Summary(ctx)
	if errors.Is(err, forecast.ErrNotFound) {
		return noData("予測は、まだありません。"), nil
	}
	if err != nil {
		return Reply{}, err
	}
	message := fmt.Sprintf("予測の当たり具合です。%d 商品のうち %d 商品で、7 日前の値をそのまま使うより正確でした。",
		summary.Products, summary.Better)
	return Reply{Outcome: Answered, Message: message, Report: summary}, nil
}
