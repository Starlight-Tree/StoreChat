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

// 欠品リスクが高い商品の内訳（docs/adr/0081-ask-about-stockout-risk.md）。
// AI は、切り口と店舗を読むだけで、数え方も、結論の文も、ここと analytics で決める。

// ToolStockoutRisk は、欠品リスクが高い商品の道具の名前。
const ToolStockoutRisk = "get_stockout_risk"

// stockoutInput は、get_stockout_risk の引数。
type stockoutInput struct {
	View  analytics.StockoutView `json:"view"`
	Store string                 `json:"store"`
}

func (s *Service) answerStockoutRisk(ctx context.Context, raw json.RawMessage) (Reply, error) {
	var input stockoutInput
	views := []analytics.StockoutView{analytics.ByProduct, analytics.ByReason, analytics.ByStore, analytics.ByDeadline}
	if !decodeStrict(raw, &input) || !slices.Contains(views, input.View) {
		return unsupported(), nil
	}
	storeName := ""
	if own, limited := access.Limited(ctx); limited {
		storeName = own.Name
	}
	var store *int
	var only *access.Store
	if strings.TrimSpace(input.Store) != "" {
		stores, err := s.findStores(ctx, input.Store)
		if err != nil {
			return Reply{}, err
		}
		if len(stores) != 1 {
			return noStore(), nil
		}
		store, storeName, only = &stores[0].ID, stores[0].Name, storeOf(stores[0])
	}

	report, err := s.sales.StockoutRisks(ctx, store)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return otherStore(), nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return noData("欠品リスクを出せません。在庫と予測が、まだそろっていません。"), nil
	case err != nil:
		return Reply{}, err
	}
	report.View, report.StoreName = input.View, storeName
	if report.View == analytics.ByStore && storeName != "" { // 1 店舗だけなので、店舗を並べる代わりに商品を答える
		report.View = analytics.ByProduct
	}
	place := ""
	if storeName != "" {
		place = storeName + "の、"
	}
	if len(report.Items) == 0 {
		return noData(place + "欠品リスクが高い商品は、ありません。"), nil
	}
	return Reply{Outcome: Answered, Message: place + stockoutHeadline(report), Report: report, Store: only}, nil
}

// reasonText は、理由ごとの、件数に続く文。
var reasonText = map[analytics.StockoutReason]string{
	analytics.MissedDelivery: "届くはずの入庫が届いていません。",
	analytics.SellingFast:    "いつもより速く売れています。",
	analytics.LittleMargin:   "次に発注できる入庫まで、在庫に余裕がありません。",
}

// stockoutHeadline は、結論の文。店舗の名前は、呼ぶ側が前に付ける。
func stockoutHeadline(report analytics.StockoutRiskReport) string {
	total := len(report.Items)
	switch report.View {
	case analytics.ByReason:
		reasons := report.Reasons()
		all := reasonsText(fmt.Sprintf("欠品リスクが高い %d 件", total), reasons, "残りの ")
		// 全部が同じ理由なら、上の 3 件も同じ
		if total <= analytics.TopRows || len(reasons) == 1 {
			return all
		}
		// 最初の画面で名指しした、機会ロスの大きい 3 件を先に言う（docs/adr/0084-verified-questions.md）
		top := analytics.StockoutRiskReport{Items: report.Items[:analytics.TopRows]}
		return reasonsText(fmt.Sprintf("機会ロスの大きい %d 件", analytics.TopRows), top.Reasons(), "") + all
	case analytics.ByStore:
		stores := report.Stores()
		text := fmt.Sprintf("欠品リスクが高い商品がいちばん多いのは、%sの %d 件です。", stores[0].Name, stores[0].Count)
		most := slices.MaxFunc(stores, func(a, b analytics.StockoutStore) int { return a.LostSales - b.LostSales })
		if most.LostSales > stores[0].LostSales {
			text += fmt.Sprintf("機会ロスは、%sの %s 円がいちばん大きい見込みです。", most.Name, amount(int64(most.LostSales)))
		}
		return text
	case analytics.ByDeadline:
		deadlines := report.Deadlines()
		if len(deadlines) == 1 {
			return fmt.Sprintf("欠品リスクが高い %d 件の発注の期限は、%s です。", total, monthDay(deadlines[0].OrderBy))
		}
		var rest []string
		for _, deadline := range deadlines[1:] {
			rest = append(rest, fmt.Sprintf("%s が %d 件", monthDay(deadline.OrderBy), deadline.Count))
		}
		return fmt.Sprintf("欠品リスクが高い商品のうち、発注の期限がいちばん早いのは %s の %d 件です。ほかは、%sです。",
			monthDay(deadlines[0].OrderBy), deadlines[0].Count, strings.Join(rest, "、"))
	default:
		text := fmt.Sprintf("欠品リスクが高い商品は %d 件です。", total)
		if most := report.Items[0]; most.LostSales > 0 { // 機会ロスの大きい順
			name := most.ProductName
			if report.StoreName == "" {
				name = most.StoreName + "の" + name
			}
			text += "機会ロスがいちばん大きい見込みなのは、" + name + "です。"
		}
		return text
	}
}

// reasonsText は、subject の理由ごとの件数の文。last は、最後の理由の件数の前に付ける言葉。
func reasonsText(subject string, reasons []analytics.StockoutReasonCount, last string) string {
	if len(reasons) == 1 {
		return subject + "は、" + reasonText[reasons[0].Reason]
	}
	text := subject + "のうち、"
	for i, reason := range reasons {
		if i == len(reasons)-1 {
			text += last
		}
		text += fmt.Sprintf("%d 件は、%s", reason.Count, reasonText[reason.Reason])
	}
	return text
}

// monthDay は、日付を「12/1」の形にする。
func monthDay(day time.Time) string { return fmt.Sprintf("%d/%d", day.Month(), day.Day()) }

// stockoutConditions は、欠品リスクが高い商品の、計算の条件。
func stockoutConditions(report analytics.StockoutRiskReport) []Condition {
	conditions := []Condition{
		{"対象", "次に発注できる入庫の前の日までに、在庫が 0 になる確率が 50% 以上の、店舗と商品の組"},
		{"在庫の日", report.AsOf.Format(time.DateOnly)},
		{"機会ロス", "欠品で売れなくなる見込みの売上。足りない見込みの数 × 基準価格"},
		{"入庫が届かなかった", fmt.Sprintf("直近 %d 日に、届くはずの日の入庫が 0 だった発注がある", analytics.RecentDays)},
		{"いつもより速く売れた", fmt.Sprintf("直近 %d 日の販売数が、その前の %d 日の %.1f 倍以上（1 日あたり）", analytics.RecentDays, analytics.UsualDays, analytics.FastRatio)},
		{"在庫に余裕がない", "上の 2 つに当てはまらない"},
		{"発注の期限", "次に発注できる入庫の日から、入荷までの日数をさかのぼった日"},
	}
	if report.StoreName != "" {
		conditions = slices.Insert(conditions, 1, Condition{"絞り込み", report.StoreName})
	}
	return conditions
}
