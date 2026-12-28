package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 行事の商品の発注の期限（docs/adr/0079-event-order-deadline.md）。
// AI は質問から行事か商品の言葉と店舗を取り出すだけで、どれに当てはまるかは、ここで名前と照らして決める。

// ToolEvents は、行事の発注の期限の道具の名前。
const ToolEvents = "get_event_deadlines"

func (s *Service) answerEvents(ctx context.Context, raw json.RawMessage) (Reply, error) {
	var input struct {
		Event string `json:"event"`
		Store string `json:"store"`
	}
	if !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	var store *int
	var only *access.Store
	place := ""
	if strings.TrimSpace(input.Store) != "" {
		stores, err := s.findStores(ctx, input.Store)
		if err != nil {
			return Reply{}, err
		}
		if len(stores) != 1 {
			return noStore(), nil
		}
		store, place, only = &stores[0].ID, stores[0].Name+"の", storeOf(stores[0])
	}
	report, err := s.sales.EventDeadlines(ctx, store)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return otherStore(), nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return noData("行事の発注の期限を出せません。在庫と予測が、まだそろっていません。"), nil
	case err != nil:
		return Reply{}, err
	}

	last := report.AsOf.AddDate(0, 0, analytics.EventHorizon)
	until := fmt.Sprintf("%d 日先（%d/%d）までの行事で、足りない見込みの商品", analytics.EventHorizon, last.Month(), last.Day())
	word := strings.TrimSpace(input.Event)
	if strings.Trim(word, "行事の商品") == "" { // 「行事の商品」のように、どの行事かを言っていない言葉は、言われていないのと同じ
		word = ""
	}
	if word != "" {
		report.Rows = slices.DeleteFunc(slices.Clone(report.Rows), func(row analytics.EventRow) bool { return !matchesEvent(row, word) })
	}
	if len(report.Rows) == 0 {
		if word != "" {
			return noData(fmt.Sprintf("%s「%s」は見つかりません。出せるのは、%sだけです。", place, word, until)), nil
		}
		if place != "" {
			place += "、"
		}
		return noData(place + until + "はありません。"), nil
	}
	subject := fmt.Sprintf("%d 日先までの行事", analytics.EventHorizon)
	if word != "" {
		subject = strings.Join(distinct(report.Rows, func(row analytics.EventRow) string { return row.EventName }), "・")
	}
	if place != "" {
		place += "、"
	}
	return Reply{Outcome: Answered, Message: place + subject + "の、発注の期限と、足りない見込みの数です。", Report: report, Store: only}, nil
}

// matchesEvent は、row が word の行事か商品か。word は、名前の一部（「かぼちゃ」）でも、行事の名前を含む言葉（「冬至の商品」）でもよい。
func matchesEvent(row analytics.EventRow, word string) bool {
	return strings.Contains(row.EventName, word) || strings.Contains(row.ProductName, word) || strings.Contains(word, row.EventName)
}

// distinct は、rows の name を、出てきた順に 1 回ずつ並べる。
func distinct(rows []analytics.EventRow, name func(analytics.EventRow) string) []string {
	var names []string
	for _, row := range rows {
		if one := name(row); !slices.Contains(names, one) {
			names = append(names, one)
		}
	}
	return names
}

// eventConditions は、行事の発注の期限の、計算の条件。
func eventConditions(report analytics.EventReport) []Condition {
	return []Condition{
		{"対象", strings.Join(distinct(report.Rows, func(row analytics.EventRow) string {
			return fmt.Sprintf("%s（%s %s）", row.ProductName, row.EventName, row.EventDate.Format(time.DateOnly))
		}), "、")},
		{"発注の期限", "行事の日までに届く最後の入庫の日から、入荷までの日数をさかのぼった日"},
		{"足りない見込み", "要る数 − その入庫までに残る在庫の見込み − 発注済みの数"},
		{"要る数", "その入庫から次の入庫の前の日までの、多めに売れたときの数（95% 点）"},
		{"行事を見る期間", span(report.AsOf.AddDate(0, 0, 1), report.AsOf.AddDate(0, 0, analytics.EventHorizon))},
	}
}
