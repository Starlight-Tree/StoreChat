package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 売上が動いた理由（docs/adr/0080-why-sales-changed.md）。
// AI は、店舗・比べる相手・月を読むだけで、差の分け方も、結論の文も、ここと analytics で決める。

// ToolSalesChange は、売上が動いた理由の道具の名前。
const ToolSalesChange = "get_sales_change"

// 結論の文の分かれ目。置いた値で、出典はない
const (
	flatChange  = 0.005   // 差が、前の売上のこの割合より小さければ「ほぼ同じ」
	sharedCause = 1.0 / 3 // 小さい方の分が、差のこの割合以上なら、客数と客単価の両方を挙げる
)

// changeInput は、get_sales_change の引数。
type changeInput struct {
	Store   string                   `json:"store"`
	Compare analytics.Comparison     `json:"compare"`
	Period  analytics.RelativePeriod `json:"period"`
	Month   string                   `json:"month"`
}

func (s *Service) answerSalesChange(ctx context.Context, raw json.RawMessage, data DataPeriod) (Reply, error) {
	var input changeInput
	if !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	query := analytics.ChangeQuery{Compare: input.Compare}
	if input.Compare == "" || input.Compare == Unspecified {
		query.Compare = analytics.PreviousYear
	}
	if query.Compare.MonthsBefore() == 0 {
		return unsupported(), nil
	}
	var refusal *Reply
	if query.Month, refusal = monthOf(input.Period, input.Month, data); refusal != nil {
		return *refusal, nil
	}
	storeName := ""
	if own, limited := access.Limited(ctx); limited {
		storeName = own.Name
	}
	var only *access.Store
	if strings.TrimSpace(input.Store) != "" {
		stores, err := s.findStores(ctx, input.Store)
		if err != nil {
			return Reply{}, err
		}
		if len(stores) != 1 {
			return noStore(), nil
		}
		query.Store, storeName, only = &stores[0].ID, stores[0].Name, storeOf(stores[0])
	}

	change, err := s.sales.SalesChange(ctx, query)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return otherStore(), nil
	case errors.Is(err, analytics.ErrNoComparison):
		return noData("比べる期間のデータがないので、売上が動いた理由を出せません。"), nil
	case err != nil:
		return Reply{}, err
	}
	change.StoreName = storeName
	return Reply{Outcome: Answered, Message: changeHeadline(change), Report: change, Store: only}, nil
}

// changeHeadline は、結論の 1 文。
func changeHeadline(change analytics.SalesChange) string {
	subject := change.From.Format(monthText) + "の売上"
	if change.StoreName != "" {
		subject = change.StoreName + "の" + subject
	}
	wholeMonth := change.To.AddDate(0, 0, 1).Day() == 1
	if !wholeMonth { // データが月の途中まで
		subject += fmt.Sprintf("（%d 日まで）", change.To.Day())
	}
	before := comparedTo(change.Compare, wholeMonth)

	diff := change.Diff()
	ratio := float64(diff) / float64(change.Before.Sales)
	if math.Abs(ratio) < flatChange {
		return fmt.Sprintf("%sは、%sとほぼ同じです（%+.1f%%）。", subject, before, ratio*100)
	}
	moved := fmt.Sprintf("%s（%.1f%%）", roundYen(absolute(diff)), math.Abs(ratio)*100)
	verb, customers, spend := "増えた", "客数が増えた", "客単価が上がった"
	both, ended := "客数が増え、客単価も上がった", "増えました"
	if diff < 0 {
		verb, customers, spend = "減った", "客数が減った", "客単価が下がった"
		both, ended = "客数が減り、客単価も下がった", "減りました"
	}
	if change.Split == nil {
		return fmt.Sprintf("%sは、%sより %s%s。", subject, before, moved, ended)
	}
	// 差と同じ向きに動いた割合。逆向きなら負
	byCustomers := float64(change.Split.Customers) / float64(diff)
	cause := "主に" + customers
	switch {
	case min(byCustomers, 1-byCustomers) >= sharedCause:
		cause = both
	case byCustomers < 0.5:
		cause = "主に" + spend
	}
	return fmt.Sprintf("%sが%sより %s%sのは、%sためです。", subject, before, moved, verb, cause)
}

// comparedTo は、比べる相手の呼び方。
func comparedTo(compare analytics.Comparison, wholeMonth bool) string {
	switch {
	case compare == analytics.PreviousMonth && wholeMonth:
		return "前の月"
	case compare == analytics.PreviousMonth:
		return "前の月の同じ期間"
	case wholeMonth:
		return "前年の同じ月"
	default:
		return "前年の同じ期間"
	}
}

// roundYen は、金額を、1 万円以上なら万円に丸めて書く。
func roundYen(amountYen int64) string {
	if amountYen < 10_000 {
		return amount(amountYen) + " 円"
	}
	return amount(int64(math.Round(float64(amountYen)/10_000))) + " 万円"
}

// changeConditions は、売上が動いた理由の、計算の条件。
func changeConditions(change analytics.SalesChange) []Condition {
	conditions := []Condition{
		{"指標", "売上額の差"},
		{"期間", span(change.From, change.To)},
		{"比べる期間", span(change.CompareFrom, change.CompareTo)},
		{"客数の分", "（今の客数 − 前の客数）× 前の客単価"},
		{"客単価の分", "売上の差 − 客数の分"},
		{"店舗とカテゴリ", fmt.Sprintf("差の大きい順に %d つ", analytics.ChangeParts)},
		{"暦の分", "土日・平日の祝日・平日の日数の差 × 比べる期間の、その種類の日の 1 日あたりの売上"},
	}
	if change.StoreName != "" {
		conditions = slices.Insert(conditions, 1, Condition{"絞り込み", change.StoreName})
	}
	return conditions
}
