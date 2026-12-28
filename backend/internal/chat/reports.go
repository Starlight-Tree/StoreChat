package chat

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// AI に渡す道具の名前（売上の集計のほか）
const (
	ToolRanking   = "get_ranking"
	ToolInventory = "get_inventory"
	ToolCustomers = "get_customers"
)

// 道具の report に入る値
const (
	ReportTurnover  = "turnover"
	ReportStockouts = "stockouts"
	ReportSpend     = "spend"
	ReportRepeat    = "repeat"
)

const defaultRankingSize = 10

// periodInput は、期間の指定。言い方（period）か、日付（from と to）のどちらか。どちらもなければ、集計の既定。
// AI は引数を全部書くので、指定がないものは none か空文字で届く。
type periodInput struct {
	Period analytics.RelativePeriod `json:"period"`
	From   string                   `json:"from"`
	To     string                   `json:"to"`
}

// resolve は、期間の指定を日付にする。形が違えば false。日付の計算は、AI にさせずにここでする。
func (p periodInput) resolve(data DataPeriod) (from, to *time.Time, ok bool) {
	if named(p.Period) {
		first, last, err := analytics.ResolvePeriod(p.Period, data.Last)
		// 日付も付いていたら、言い方と同じ期間を指すときだけ実行する
		if err != nil || !agrees(p.From, first) || !agrees(p.To, last) {
			return nil, nil, false
		}
		return &first, &last, true
	}
	if p.From == "" && p.To == "" {
		return nil, nil, true
	}
	first, fromErr := time.Parse(time.DateOnly, p.From)
	last, toErr := time.Parse(time.DateOnly, p.To)
	if fromErr != nil || toErr != nil {
		return nil, nil, false
	}
	return &first, &last, true
}

// given は、期間が、言い方か日付で指定されているか。
func (p periodInput) given() bool { return named(p.Period) || p.From != "" || p.To != "" }

// named は、期間が言い方で指定されているか。
func named(period analytics.RelativePeriod) bool { return period != "" && period != Unspecified }

// agrees は、日付が書かれていないか、day と同じ。
func agrees(date string, day time.Time) bool { return date == "" || date == day.Format(time.DateOnly) }

// outside は、期間がデータのある範囲と重ならないか。
func outside(from, to *time.Time, data DataPeriod) bool {
	return from != nil && to != nil && (to.Before(data.First) || from.After(data.Last))
}

// resolveMonth は「this_month」「last_month」「2026-09」を月にする。空なら nil。
func resolveMonth(value string, data DataPeriod) (*time.Time, bool) {
	if value == "" {
		return nil, true
	}
	switch period := analytics.RelativePeriod(value); period {
	case analytics.ThisMonth, analytics.LastMonth:
		first, _, err := analytics.ResolvePeriod(period, data.Last)
		return &first, err == nil
	}
	month, err := time.Parse("2006-01", value)
	return &month, err == nil
}

// rankingInput は、get_ranking の引数。
type rankingInput struct {
	Store string `json:"store"`
	N     *int   `json:"n"`
	periodInput
}

func (s *Service) answerRanking(ctx context.Context, raw json.RawMessage, data DataPeriod) (Reply, error) {
	var input rankingInput
	if !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	query := analytics.RankingQuery{N: defaultRankingSize}
	if input.N != nil {
		query.N = *input.N
	}
	var ok bool
	if query.From, query.To, ok = input.resolve(data); !ok {
		return unsupported(), nil
	}
	if outside(query.From, query.To, data) {
		return outOfPeriod(data), nil
	}
	ctx, only, refusal, err := s.narrow(ctx, input.Store)
	if err != nil {
		return Reply{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	ranking, err := s.sales.Rank(ctx, query)
	if errors.Is(err, analytics.ErrInvalidQuery) {
		return unsupported(), nil
	}
	if err != nil {
		return Reply{}, err
	}
	return Reply{Outcome: Answered, Message: rankingMessage(ranking, only), Report: ranking, Store: only}, nil
}

// monthlyInput は、月ごとの指標の指定。
type monthlyInput struct {
	Report string                   `json:"report"`
	Store  string                   `json:"store"`
	Period analytics.RelativePeriod `json:"period"`
	Month  string                   `json:"month"`
}

// monthly は、月ごとの指標の指定を読む。答えられない指定なら、返す断りを refusal に入れる。
func monthly(raw json.RawMessage, data DataPeriod, reports ...string) (input monthlyInput, month *time.Time, refusal *Reply) {
	reply := unsupported()
	if !decodeStrict(raw, &input) || !slices.Contains(reports, input.Report) {
		return input, nil, &reply
	}
	month, refusal = monthOf(input.Period, input.Month, data)
	return input, month, refusal
}

// monthOf は、月の言い方（period）か数字（value）を月にする。どちらもなければ nil。答えられない指定なら、返す断りを refusal に入れる。
func monthOf(period analytics.RelativePeriod, value string, data DataPeriod) (month *time.Time, refusal *Reply) {
	reply := unsupported()
	month, ok := resolveMonth(value, data)
	if named(period) {
		// 月の数字も書かれていたら、言い方と同じ月を指すときだけ実行する
		chosen, known := resolveMonth(string(period), data)
		ok = ok && known && (month == nil || month.Equal(*chosen))
		month = chosen
	}
	if !ok {
		return nil, &reply
	}
	if month != nil {
		end := month.AddDate(0, 1, -1)
		if outside(month, &end, data) {
			reply = outOfPeriod(data)
			return nil, &reply
		}
	}
	return month, nil
}

const monthText = "2006年1月"

func (s *Service) answerInventory(ctx context.Context, raw json.RawMessage, data DataPeriod) (Reply, error) {
	input, month, refusal := monthly(raw, data, ReportTurnover, ReportStockouts)
	if refusal != nil {
		return *refusal, nil
	}
	ctx, only, refusal, err := s.narrow(ctx, input.Store)
	if err != nil {
		return Reply{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	if input.Report == ReportStockouts {
		stockouts, err := s.sales.Stockouts(ctx, month)
		if err != nil {
			return Reply{}, err
		}
		return Reply{Outcome: Answered, Message: monthIn(only, stockouts.Month) + "欠品が多い商品です。", Report: stockouts, Store: only}, nil
	}
	inventory, err := s.sales.Inventory(ctx, month)
	if err != nil {
		return Reply{}, err
	}
	return Reply{Outcome: Answered, Message: monthIn(only, inventory.Month) + byStoreUnless(only) + "在庫の回転率と販売率です。", Report: inventory, Store: only}, nil
}

func (s *Service) answerCustomers(ctx context.Context, raw json.RawMessage, data DataPeriod) (Reply, error) {
	input, month, refusal := monthly(raw, data, ReportSpend, ReportRepeat)
	if refusal != nil {
		return *refusal, nil
	}
	if input.Report == ReportRepeat {
		if strings.TrimSpace(input.Store) != "" { // 地域ごとの表なので、店舗では絞れない
			return unfilteredName(), nil
		}
		repeat, err := s.sales.Repeat(ctx, month)
		if errors.Is(err, access.ErrForbidden) {
			return Reply{Outcome: RefusedOutOfScope, Message: "地域ごとのリピート率は、本部だけが見られます。"}, nil
		}
		if err != nil {
			return Reply{}, err
		}
		return Reply{Outcome: Answered, Message: repeat.Month.Format(monthText) + "の、地域別のリピート率です。", Report: repeat}, nil
	}
	ctx, only, refusal, err := s.narrow(ctx, input.Store)
	if err != nil {
		return Reply{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	spend, err := s.sales.Spend(ctx, month)
	if err != nil {
		return Reply{}, err
	}
	return Reply{Outcome: Answered, Message: monthIn(only, spend.Month) + byStoreUnless(only) + "客数と客単価です。", Report: spend, Store: only}, nil
}

// monthIn は、月ごとの指標の答えの文の頭（「2026年11月の、」。1 店舗だけなら「渋谷店の2026年11月の、」）。
func monthIn(only *access.Store, month time.Time) string {
	text := month.Format(monthText) + "の、"
	if only != nil {
		text = only.Name + "の" + text
	}
	return text
}

// byStoreUnless は、店舗ごとに並ぶ表の「店舗別の」。1 店舗だけなら空。
func byStoreUnless(only *access.Store) string {
	if only != nil {
		return ""
	}
	return "店舗別の"
}
