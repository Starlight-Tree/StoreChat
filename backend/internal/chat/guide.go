package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/forecast"
	"storechat/internal/preference"
	"storechat/internal/usage"
)

// ガイド: 選んだ条件から、AI を呼ばずに、チャットと同じ答えを返す（docs/adr/0019-guide-mode.md）。
// 集計は、AI が選んだときと同じ関数が作る。だから、数字も返答文も同じになる。

// guideLimitMessage は、ガイドの 1 日の回数の上限（docs/adr/0028-guide-daily-limit.md）で断るときの文。画面のボタンと同じ名前で書く。
const guideLimitMessage = "「選んで質問する」を今日使える回数を、使い切りました。明日また使えます。"

// guideLimitReply は、ガイドの上限の断り。結果は付かず、記録もしない。
func guideLimitReply() Reply { return Reply{Outcome: RefusedLimit, Message: guideLimitMessage} }

// GuideTopic は、ガイドで選ぶ「知りたいこと」。
type GuideTopic string

const (
	GuideSales            GuideTopic = "sales"
	GuideRanking          GuideTopic = "ranking"
	GuideInventory        GuideTopic = "inventory"
	GuideStockouts        GuideTopic = "stockouts"
	GuideSpend            GuideTopic = "spend"
	GuideRepeat           GuideTopic = "repeat"
	GuideForecast         GuideTopic = "forecast"
	GuideForecastAccuracy GuideTopic = "forecast_accuracy"
)

// GuideTopics は、ガイドで選べる種類。質問カタログの集計・予測の種類と同じ範囲にする（T-128）。
func GuideTopics() []GuideTopic {
	return []GuideTopic{GuideSales, GuideRanking, GuideInventory, GuideStockouts, GuideSpend, GuideRepeat,
		GuideForecast, GuideForecastAccuracy}
}

// GuideRequest は、ガイドで選んだ条件。種類に要る項目だけを入れる。入れていない項目は、既定値になる。
type GuideRequest struct {
	Topic     GuideTopic
	GroupBy   []analytics.Dimension    // 売上
	Compare   analytics.Comparison     // 売上（任意）
	Period    analytics.RelativePeriod // 売上・売れ筋
	Month     string                   // 月ごとの指標。this_month・last_month・YYYY-MM。空なら、データの最終日の月
	N         int                      // 売れ筋の件数（5・10・20。0 なら 10）
	ProductID int                      // 予測
	StoreID   *int                     // 予測（任意）。商品で絞った売上にも付く（質問で店舗を言われたときの、商品の候補）
	Days      int                      // 予測の日数（7・14・28。0 なら 28）

	// 商品の候補で選んだ条件（docs/adr/0071-product-sales.md）
	ProductIDs  []int      // 売上を絞る商品
	ProductWord string     // 候補を出した言葉（売上・予測）。2 商品以上の呼び名と、ほかの候補に使う
	From, To    *time.Time // 売上の期間。Period の代わり（質問が日付で言われたとき）
	Remember    bool       // 選んだ商品を、ProductWord の答えとして覚える（docs/adr/0077-remembered-answers.md）
	// Compare は、本人が選んだ比べ方（覚えている設定）から付いた。答えるときの設定に合わせ直す
	DefaultCompare bool
}

// size は、売れ筋の件数。指定がなければ既定値。
func (r GuideRequest) size() int {
	if r.N == 0 {
		return defaultRankingSize
	}
	return r.N
}

// horizon は、予測の日数。指定がなければ既定値。
func (r GuideRequest) horizon() int {
	if r.Days == 0 {
		return forecast.MaxHorizon
	}
	return r.Days
}

var (
	// ErrInvalidGuide は、一覧にない値や、組み合わせが合わない条件を表す。
	ErrInvalidGuide = errors.New("ガイドの指定に誤りがあります")
	// ErrGuideNotFound は、選んだ商品か、その予測がないことを表す。
	ErrGuideNotFound = errors.New("ガイドで選んだ商品か、その予測が見つかりません")
)

// ガイドで選べる期間の言い方と、質問の文での呼び方
var guidePeriods = map[analytics.RelativePeriod]string{
	analytics.ThisMonth:   "今月",
	analytics.LastMonth:   "先月",
	analytics.Last3Months: "直近 3 か月",
	analytics.Last4Weeks:  "直近 4 週",
}

var (
	guideRankingSizes = []int{5, 10, 20}
	guideDays         = []int{7, 14, 28}
)

// guideFields は、条件の項目のうち、どれを使うか。
type guideFields struct{ groupBy, compare, period, month, n, product, store, days, products, word, dates bool }

// 種類ごとに使う項目。ほかの項目が入っていたら、誤りにする
var guideUses = map[GuideTopic]guideFields{
	GuideSales:            {groupBy: true, compare: true, period: true, products: true, word: true, dates: true, store: true},
	GuideRanking:          {period: true, n: true},
	GuideInventory:        {month: true},
	GuideStockouts:        {month: true},
	GuideSpend:            {month: true},
	GuideRepeat:           {month: true},
	GuideForecast:         {product: true, store: true, days: true, word: true},
	GuideForecastAccuracy: {},
}

func (r GuideRequest) given() guideFields {
	return guideFields{groupBy: len(r.GroupBy) > 0, compare: r.Compare != "", period: r.Period != "", month: r.Month != "",
		n: r.N != 0, product: r.ProductID != 0, store: r.StoreID != nil, days: r.Days != 0,
		products: len(r.ProductIDs) > 0, word: r.ProductWord != "", dates: r.From != nil || r.To != nil}
}

func invalidGuide(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidGuide, reason) }

// validate は、条件が、一覧にある値で、組み合わせが合っているかを確かめる。
func (r GuideRequest) validate(data DataPeriod) error {
	uses, ok := guideUses[r.Topic]
	if !ok {
		return invalidGuide("知らない種類です")
	}
	given := r.given()
	if (given.groupBy && !uses.groupBy) || (given.compare && !uses.compare) || (given.period && !uses.period) ||
		(given.month && !uses.month) || (given.n && !uses.n) || (given.product && !uses.product) ||
		(given.store && !uses.store) || (given.days && !uses.days) || (given.products && !uses.products) ||
		(given.word && !uses.word) || (given.dates && !uses.dates) {
		return invalidGuide("この種類に使えない項目があります")
	}
	if r.ProductIDs != nil && !given.products {
		return invalidGuide("絞る商品の番号が 1 つもありません")
	}
	if given.word && strings.TrimSpace(r.ProductWord) == "" {
		return invalidGuide("商品を探した言葉が空白だけです")
	}
	if r.Remember && (!given.word || (r.Topic == GuideSales && len(r.ProductIDs) != 1)) {
		return invalidGuide("覚えられるのは、言葉で探した 1 つの商品だけです")
	}
	if r.DefaultCompare && (!given.word || !given.compare) {
		return invalidGuide("本人が選んだ比べ方は、商品の候補だけに付きます")
	}
	if uses.period && !given.dates {
		if _, known := guidePeriods[r.Period]; !known {
			return invalidGuide("期間を選んでください")
		}
	}
	switch r.Topic {
	case GuideSales:
		if !given.products && (given.word || given.dates || given.store) {
			return invalidGuide("商品を選んだときだけ使える項目です")
		}
		if given.dates && given.period {
			return invalidGuide("期間の指定が 2 つあります")
		}
		if r.totals() && !given.word {
			return invalidGuide("合計する商品を探した言葉がありません")
		}
		query, err := r.salesQuery(data)
		if err != nil {
			return invalidGuide("期間を読めません")
		}
		if (len(r.GroupBy) > 2 && !given.products) || query.Validate() != nil {
			return invalidGuide("切り口と比べる相手の組み合わせが合いません")
		}
	case GuideRanking:
		if r.N != 0 && !slices.Contains(guideRankingSizes, r.N) {
			return invalidGuide("件数が一覧にありません")
		}
	case GuideInventory, GuideStockouts, GuideSpend, GuideRepeat:
		if _, ok := resolveMonth(r.Month, data); !ok {
			return invalidGuide("月の形が違います")
		}
	case GuideForecast:
		// 商品の候補から選んだときは、文章の質問の日数（「明日」なら 1）を引き継ぐ
		known := r.Days == 0 || slices.Contains(guideDays, r.Days) || given.word && r.Days >= 1 && r.Days <= forecast.MaxHorizon
		if r.ProductID <= 0 || (r.StoreID != nil && *r.StoreID <= 0) || !known {
			return invalidGuide("商品・店舗・日数を確かめてください")
		}
	}
	return nil
}

// Guide は、userID が選んだ条件の答えを返す。AI は呼ばず、文章の質問の利用上限に数えない。
// ガイドの 1 日の回数の上限（ADR-0028）に達していれば、集計も記録もせずに、上限の断りを返す。
// 条件が合わなければ ErrInvalidGuide、見られない範囲なら access.ErrForbidden、商品がなければ ErrGuideNotFound を返す。
func (s *Service) Guide(ctx context.Context, userID int, conversation string, request GuideRequest) (Reply, error) {
	if s.usage != nil {
		if err := s.usage.CheckGuide(ctx, userID); errors.Is(err, usage.ErrLimitReached) {
			return guideLimitReply(), nil
		} else if err != nil {
			return Reply{}, err
		}
	}
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return Reply{}, err
	}
	data := DataPeriod{First: first, Last: last}
	if err := request.validate(data); err != nil {
		return Reply{}, err
	}
	var used []preference.Preference
	if request.DefaultCompare {
		request, used = s.followComparison(ctx, userID, request)
	}
	reply, subject, err := s.guideReply(ctx, request, data)
	if err != nil {
		return Reply{}, err
	}
	reply.use(used...)
	if s.usage != nil {
		// 利用者が待つのをやめても、残す
		id, err := s.usage.RecordGuide(context.WithoutCancel(ctx), userID, request.question(subject), string(reply.Outcome))
		if errors.Is(err, usage.ErrLimitReached) {
			return guideLimitReply(), nil // 確かめたあとに、同時に届いた答えで上限に達した
		} else if err != nil {
			slog.ErrorContext(ctx, "ガイドの答えを記録できません", "error", err)
		} else {
			if s.memory != nil && conversation != "" {
				s.remember(context.WithoutCancel(ctx), id, conversation, reply)
			}
			reply.LogID = id
		}
	}
	if request.Remember && reply.Outcome == Answered {
		s.memorize(ctx, userID, request.picked(), &reply)
	}
	return reply, nil
}

// salesQuery は、売上の条件を、集計の指定にする。
func (r GuideRequest) salesQuery(data DataPeriod) (analytics.Query, error) {
	query := analytics.Query{GroupBy: r.GroupBy, Compare: r.Compare, ProductIDs: r.ProductIDs, From: r.From, To: r.To}
	if r.Period != "" {
		first, last, err := analytics.ResolvePeriod(r.Period, data.Last)
		if err != nil {
			return analytics.Query{}, err
		}
		query.From, query.To = &first, &last
	}
	return query, nil
}

// periodText は、売上の期間の呼び方（「直近 3 か月」「2026年11月」）。
func (r GuideRequest) periodText() string {
	if r.From == nil || r.To == nil {
		return guidePeriods[r.Period]
	}
	if first := analytics.FirstOfMonth(*r.From); r.From.Equal(first) && r.To.Equal(first.AddDate(0, 1, -1)) {
		return r.From.Format(monthText)
	}
	return span(*r.From, *r.To)
}

// guideReply は、条件の答えを作る。subject は、絞った商品か、予測の対象の呼び名（質問の文に使う）。
func (s *Service) guideReply(ctx context.Context, r GuideRequest, data DataPeriod) (reply Reply, subject string, err error) {
	switch r.Topic {
	case GuideSales:
		if len(r.ProductIDs) > 0 {
			return s.guideProductSales(ctx, r, data)
		}
		fields := map[string]any{"group_by": r.GroupBy, "period": r.Period}
		if r.Compare != "" {
			fields["compare"] = r.Compare
		}
		reply, err = s.answerSales(ctx, asker{}, rawInput(fields), data)
	case GuideRanking:
		reply, err = s.answerRanking(ctx, rawInput(map[string]any{"n": r.size(), "period": r.Period}), data)
	case GuideInventory, GuideStockouts, GuideSpend, GuideRepeat:
		reply, err = s.monthlyReply(ctx, r.Topic, r.Month, data)
	case GuideForecast:
		return s.guideForecast(ctx, r, data)
	case GuideForecastAccuracy:
		reply, err = s.answerAccuracy(ctx, rawInput(map[string]any{}))
	}
	return reply, "", err
}

// monthlyReply は、月ごとの指標（在庫・欠品・客単価・リピート率）の答えを作る。ガイドと A3 のレポートが使う。
func (s *Service) monthlyReply(ctx context.Context, topic GuideTopic, month string, data DataPeriod) (Reply, error) {
	switch topic {
	case GuideInventory:
		return s.answerInventory(ctx, rawInput(map[string]any{"report": ReportTurnover, "month": month}), data)
	case GuideStockouts:
		return s.answerInventory(ctx, rawInput(map[string]any{"report": ReportStockouts, "month": month}), data)
	case GuideSpend:
		return s.answerCustomers(ctx, rawInput(map[string]any{"report": ReportSpend, "month": month}), data)
	case GuideRepeat:
		// 地域の値は、ほかの店舗の客も数えるので、店長には見せない（ADR-0014）
		if _, limited := access.Limited(ctx); limited {
			return Reply{}, access.ErrForbidden
		}
		return s.answerCustomers(ctx, rawInput(map[string]any{"report": ReportRepeat, "month": month}), data)
	}
	return Reply{}, fmt.Errorf("月ごとの指標ではありません: %q", topic)
}

// rawInput は、集計の関数に渡す、AI の道具の入力と同じ形の JSON を作る。
func rawInput(fields map[string]any) json.RawMessage {
	raw, _ := json.Marshal(fields)
	return raw
}

func (s *Service) guideForecast(ctx context.Context, r GuideRequest, data DataPeriod) (Reply, string, error) {
	if s.forecasts == nil {
		return unsupported(), "", nil
	}
	days := r.horizon()
	result, err := s.forecasts.Get(ctx, forecast.Query{ProductID: r.ProductID, StoreID: r.StoreID, HorizonDays: days})
	switch {
	case errors.Is(err, access.ErrForbidden):
		return Reply{}, "", err
	case errors.Is(err, forecast.ErrNotFound):
		return Reply{}, "", ErrGuideNotFound
	case errors.Is(err, forecast.ErrInvalidQuery):
		return Reply{}, "", invalidGuide("予測の指定が合いません")
	case err != nil:
		return Reply{}, "", err
	}
	reply := forecastReply(result, days)
	if r.ProductWord == "" {
		return reply, forecastSubject(result), nil
	}
	// 商品の候補から選んだ予測には、ほかの候補も付ける
	if !strings.Contains(result.Product.Name, r.ProductWord) {
		return Reply{}, "", invalidGuide("商品の名前に、その言葉がありません")
	}
	products, err := s.sales.Products(ctx)
	if err != nil {
		return Reply{}, "", err
	}
	store := ""
	if result.Store != nil {
		store = result.Store.Name
	}
	reply.Choices, err = s.forecastChoices(ctx, matchProducts(products, r.ProductWord), r.ProductID, r, store, data)
	return reply, forecastSubject(result), err
}

// question は、選んだ条件を文にしたもの。質問ログと、会話の履歴の題名になる。
func (r GuideRequest) question(subject string) string {
	switch r.Topic {
	case GuideSales:
		detail := r.periodText()
		if r.Compare != "" {
			detail += "・" + comparisonLabels[r.Compare]
		}
		what := "売上"
		if subject != "" {
			what = spaced(subject) + "の売上"
		}
		if r.totals() {
			what += "の合計"
		}
		return what + "を、" + analytics.DimensionText(r.GroupBy) + "に見る（" + detail + "）"
	case GuideRanking:
		return "売れ筋・死に筋を見る（" + guidePeriods[r.Period] + "・上位 " + strconv.Itoa(r.size()) + " 件）"
	case GuideInventory:
		return "店舗ごとの在庫の回転率を見る（" + monthLabel(r.Month) + "）"
	case GuideStockouts:
		return "欠品が多い商品を見る（" + monthLabel(r.Month) + "）"
	case GuideSpend:
		return "店舗ごとの客単価を見る（" + monthLabel(r.Month) + "）"
	case GuideRepeat:
		return "地域ごとのリピート率を見る（" + monthLabel(r.Month) + "）"
	case GuideForecast:
		return spaced(subject) + "の販売数の予測を見る（" + strconv.Itoa(r.horizon()) + " 日先まで）"
	default:
		return "予測の当たり具合を見る"
	}
}

// monthLabel は、月の指定を、質問の文での呼び方にする。
func monthLabel(month string) string {
	switch month {
	case "":
		return "最新の月"
	case string(analytics.ThisMonth):
		return "今月"
	case string(analytics.LastMonth):
		return "先月"
	}
	return month[:4] + "年" + strconv.Itoa(int(month[5]-'0')*10+int(month[6]-'0')) + "月"
}
