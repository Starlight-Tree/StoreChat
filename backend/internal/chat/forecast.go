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
	"storechat/internal/preference"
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

func noStore() Reply { return noData("その名前の店舗は見つかりません。") }

// forecastInput は、get_forecast の引数。
type forecastInput struct {
	Product string `json:"product"`
	Store   string `json:"store"`
	Days    *int   `json:"days"`
}

func (s *Service) answerForecast(ctx context.Context, who asker, raw json.RawMessage, data DataPeriod) (Reply, error) {
	var input forecastInput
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
	products, err := s.sales.Products(ctx)
	if err != nil {
		return Reply{}, err
	}
	askWhich := Reply{Outcome: Clarify, Message: whichForecast, asked: preference.ForecastProduct}
	unnamed := strings.TrimSpace(input.Product) == ""
	var used []preference.Preference
	if unnamed {
		// 商品を言われていなければ、覚えている商品の名前で聞かれたのと同じに答える（ADR-0077）
		saved, preferred := who.preferredProduct(preference.ForecastProduct, "", products)
		if len(preferred) == 0 {
			return askWhich, nil
		}
		input.Product, products, used = preferred[0].Name, preferred, append(used, saved)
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
			return noStore(), nil
		}
		query.StoreID, store = &stores[0].ID, stores[0].Name
	}

	query.ProductID = found.single()
	if query.ProductID == 0 {
		if saved, preferred := who.preferredProduct(preference.Product, found.word, found.products); len(preferred) > 0 {
			query.ProductID, used = preferred[0].ID, append(used, saved)
		}
	}
	request := GuideRequest{Topic: GuideForecast, StoreID: query.StoreID, Days: query.HorizonDays, ProductWord: found.word}
	askAgain := func() (Reply, error) {
		choices, err := s.forecastChoices(ctx, found, 0, request, store, data)
		return Reply{Outcome: Clarify, Message: found.asked(), Choices: choices, asked: preference.Product}, err
	}
	if query.ProductID == 0 {
		return askAgain()
	}

	result, err := s.forecasts.Get(ctx, query)
	if errors.Is(err, access.ErrForbidden) {
		return otherStore(), nil
	}
	if errors.Is(err, forecast.ErrNotFound) {
		// 覚えている商品に予測がなければ、使わずに聞き返す
		if unnamed {
			return askWhich, nil
		}
		if len(used) > 0 {
			return askAgain()
		}
		name := found.products[slices.IndexFunc(found.products, func(p analytics.CatalogProduct) bool { return p.ID == query.ProductID })].Name
		return noData(spaced(name) + "の予測は、まだありません。"), nil
	}
	if err != nil {
		return Reply{}, err
	}
	choices, err := s.forecastChoices(ctx, found, query.ProductID, request, store, data)
	if err != nil {
		return Reply{}, err
	}
	reply := forecastReply(result, query.HorizonDays)
	reply.Note, reply.Choices = found.exactNote(), choices
	reply.use(used...)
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
	reply := Reply{Outcome: Answered, Message: message, Report: result}
	if result.Store != nil {
		reply.Store = &access.Store{ID: result.Store.ID, Name: result.Store.Name}
	}
	return reply
}

// spaced は、半角で終わる名前（「牛乳 1L」）の後ろに空白を足す。
func spaced(name string) string {
	if last, _ := utf8.DecodeLastRuneInString(name); last < utf8.RuneSelf {
		return name + " "
	}
	return name
}

// storeOf は、名前で見つけた店舗を、結果を絞った店舗にする。
func storeOf(found analytics.Entity) *access.Store {
	return &access.Store{ID: found.ID, Name: found.Name}
}

// narrow は、道具の store で言われた 1 店舗だけを見る context と、その店舗を返す（docs/adr/0084-verified-questions.md）。
// 絞り方は、店長の画面と同じ（docs/adr/0014-roles.md）。言われていなければ、ctx のままで、店舗は nil。
// 1 つに決まらないか、店長がほかの店舗を求めたら、返す断りを refusal に入れる。
func (s *Service) narrow(ctx context.Context, name string) (narrowed context.Context, only *access.Store, refusal *Reply, err error) {
	if strings.TrimSpace(name) == "" {
		return ctx, nil, nil, nil
	}
	stores, err := s.findStores(ctx, name)
	if err != nil {
		return ctx, nil, nil, err
	}
	if len(stores) != 1 {
		reply := noStore()
		return ctx, nil, &reply, nil
	}
	only = storeOf(stores[0])
	if own, limited := access.Limited(ctx); limited && own.ID != only.ID {
		reply := otherStore()
		return ctx, nil, &reply, nil
	}
	return access.Limit(ctx, *only), only, nil, nil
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
