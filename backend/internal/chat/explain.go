package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/forecast"
)

// 計算方法の説明の道具の名前
const ToolExplain = "explain_calculation"

const nothingToExplain = "まだ、説明できる結果がありません。先に「月別の店舗売上を見せて」のように聞いてください。"

const lostCalculation = "直前の結果の計算方法は、記録できませんでした。もう一度、質問してください。"

// 条件を残せなかった結果の印。これより前の結果を、直前のものとして説明しないために残す
var lostBasis = []byte("{}")

// Memory は、会話ごとに、結果の計算の条件を覚える（docs/adr/0013-conversation.md）。
type Memory interface {
	// Remember は、logID の質問に、会話の番号と条件を書き足す。結果がない答えでは、basis は nil。
	Remember(ctx context.Context, logID int64, conversation string, basis []byte) error
	// Recall は、userID の conversation の会話で、いちばん新しい条件を返す。なければ nil。
	Recall(ctx context.Context, userID int, conversation string) ([]byte, error)
}

// Condition は、計算の条件の 1 つ。
type Condition struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Calculation は、ある結果の計算方法（C-10）。結果を作ったときの値を持つ。
type Calculation struct {
	Conditions []Condition `json:"conditions"`
	DataFrom   time.Time   `json:"data_from"`  // 使ったデータの最初の日
	DataTo     time.Time   `json:"data_to"`    // 使ったデータの最後の日
	UpdatedOn  time.Time   `json:"updated_on"` // データを作った日。分からなければゼロ
}

// explain は、この会話の直前の結果の計算方法を返す。
func (s *Service) explain(ctx context.Context, who asker, raw json.RawMessage) (Reply, error) {
	if !decodeStrict(raw, &struct{}{}) {
		return unsupported(), nil
	}
	var stored []byte
	if s.memory != nil && who.conversation != "" {
		var err error
		if stored, err = s.memory.Recall(ctx, who.userID, who.conversation); err != nil {
			return Reply{}, err
		}
	}
	if stored == nil {
		return Reply{Outcome: Clarify, Message: nothingToExplain}, nil
	}
	var calculation Calculation
	if err := json.Unmarshal(stored, &calculation); err != nil {
		return Reply{}, fmt.Errorf("計算の条件を読めません: %w", err)
	}
	if len(calculation.Conditions) == 0 {
		return Reply{Outcome: Clarify, Message: lostCalculation}, nil
	}
	return Reply{Outcome: Answered, Message: "直前の結果の計算方法です。", Report: calculation}, nil
}

// attach は、記録した質問に、会話の番号を先に付ける。回答を待っている間の質問と、答えられなかった質問も、
// 会話と一緒に削除できる（docs/adr/0048-delete-conversation.md）。
func (s *Service) attach(ctx context.Context, logID int64, conversation string) {
	if s.memory == nil || conversation == "" || logID == 0 {
		return
	}
	if err := s.memory.Remember(context.WithoutCancel(ctx), logID, conversation, nil); err != nil {
		slog.ErrorContext(ctx, "質問に会話の番号を付けられません", "error", err)
	}
}

// remember は、答えを会話に残す。残せなくても、答えは返す。
func (s *Service) remember(ctx context.Context, logID int64, conversation string, reply Reply) {
	basis, err := s.basis(ctx, reply)
	if err != nil {
		slog.ErrorContext(ctx, "計算の条件を作れません", "error", err)
		basis = lostBasis
	}
	if err := s.memory.Remember(ctx, logID, conversation, basis); err != nil {
		slog.ErrorContext(ctx, "答えを会話に残せません", "error", err)
	}
}

// basis は、結果の計算方法を、保存する形にする。結果がない答えと、計算方法の説明は nil。
func (s *Service) basis(ctx context.Context, reply Reply) ([]byte, error) {
	conditions := scopedConditions(ctx, reply)
	if conditions == nil {
		return nil, nil
	}
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return nil, err
	}
	updated, err := s.sales.UpdatedOn(ctx)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Calculation{Conditions: conditions, DataFrom: first, DataTo: last, UpdatedOn: updated})
}

// scopedConditions は、計算の条件に、結果を絞った 1 店舗（質問で言われた店舗か、店長の担当の店舗）を足したもの。結果がなければ nil。
func scopedConditions(ctx context.Context, reply Reply) []Condition {
	conditions := conditionsOf(reply)
	if conditions == nil {
		return nil
	}
	// 店長の結果は担当の店舗だけなので、条件にも残す。予測の当たり具合は、店舗で絞らない
	store, limited := access.Limited(ctx)
	if !limited && reply.Store != nil {
		store, limited = *reply.Store, true
	}
	if limited {
		if _, summary := reply.Report.(forecast.Summary); !summary {
			conditions = append(conditions, Condition{"店舗", store.Name + "だけ"})
		}
	}
	return conditions
}

func span(from, to time.Time) string {
	return from.Format(time.DateOnly) + " 〜 " + to.Format(time.DateOnly)
}

// conditionsOf は、結果の種類ごとの計算の条件。結果がなければ nil。
func conditionsOf(reply Reply) []Condition {
	if reply.Outcome != Answered {
		return nil
	}
	switch report := reply.Report.(type) {
	case nil:
		if reply.Result == nil {
			return nil
		}
		return salesConditions(*reply.Result)
	case analytics.Ranking:
		return []Condition{
			{"指標", "商品ごとの売上額の合計"},
			{"期間", span(report.From, report.To)},
			{"並べ方", fmt.Sprintf("多い順の %d 件と、少ない順の %d 件", len(report.Top), len(report.Bottom))},
		}
	case analytics.InventoryReport:
		return []Condition{
			{"回転率", "月の販売数 ÷ 日ごとの在庫の平均"},
			{"販売率", "月の販売数 ÷（月の販売数 ＋ 月末の在庫）"},
			{"切り口", "店舗別"},
			{"期間", report.Month.Format(monthText)},
		}
	case analytics.StockoutReport:
		return []Condition{
			{"指標", "欠品の日数（店舗ごとに数えて合計）"},
			{"並べ方", "日数の多い商品から 20 件まで"},
			{"期間", report.Month.Format(monthText)},
		}
	case analytics.SpendReport:
		return []Condition{
			{"客単価", "月の売上額 ÷ 月の客数"},
			{"切り口", "店舗別"},
			{"期間", report.Month.Format(monthText)},
		}
	case analytics.RepeatReport:
		return []Condition{
			{"リピート率", "その月に 2 回以上来た会員 ÷ その月に来た会員"},
			{"切り口", "地域別"},
			{"期間", report.Month.Format(monthText)},
		}
	case analytics.EventReport:
		return eventConditions(report)
	case analytics.SalesChange:
		return changeConditions(report)
	case analytics.StockoutRiskReport:
		return stockoutConditions(report)
	case forecast.Forecast:
		return forecastConditions(report)
	case Exploration:
		return explorationConditions(report)
	case forecast.Summary:
		return []Condition{
			{"指標", "RMSSE（予測の誤差。小さいほど当たる）"},
			{"確かめた期間", span(report.Accuracy.From, report.Accuracy.To)},
			{"確かめ方", "この期間を隠して予測し、実際の販売数と比べる"},
			{"比べる基準", "直前の 1 週間の、同じ曜日の値をそのまま使う"},
			{"対象", fmt.Sprintf("%d 商品の平均（商品ごとに、全店舗の合計で比べる）", report.Products)},
		}
	default: // 計算方法の説明そのもの
		return nil
	}
}

func salesConditions(result analytics.Result) []Condition {
	conditions := []Condition{{"指標", "売上額の合計"}}
	if result.Filter != nil {
		conditions = append(conditions, Condition{"商品", result.Filter.Label()})
	}
	conditions = append(conditions,
		Condition{"切り口", analytics.DimensionText(result.GroupBy)},
		Condition{"期間", span(result.From, result.To)})
	if result.Compare != "" {
		conditions = append(conditions,
			Condition{"比べる期間", span(result.CompareFrom, result.CompareTo)},
			Condition{comparisonLabels[result.Compare], "期間の売上額 ÷ 比べる期間の売上額"})
	}
	return conditions
}

func forecastConditions(report forecast.Forecast) []Condition {
	store := "全店舗の合計"
	if report.Store != nil {
		store = report.Store.Name
	}
	method := "曜日や日付と、28 日以上前の販売数から、LightGBM で予測"
	if report.Method == forecast.MethodEvent {
		method = "去年までの同じ行事の売れ方を、行事までの日数でそろえて平均"
	}
	conditions := []Condition{
		{"対象", fmt.Sprintf("%s（%s）の販売数", report.Product.Name, store)},
		{"方法", method},
		{"使った実績", report.TrainedUntil.Format(time.DateOnly) + " まで"},
	}
	if n := len(report.Predictions); n > 0 {
		conditions = append(conditions, Condition{"予測の期間", span(report.Predictions[0].Date, report.Predictions[n-1].Date)})
	}
	return conditions
}
