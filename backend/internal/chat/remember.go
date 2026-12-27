package chat

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	"storechat/internal/analytics"
	"storechat/internal/forecast"
	"storechat/internal/preference"
)

// 聞き返しへの答えを、その人の分だけ覚え、次に聞き返すはずの所で使う（docs/adr/0077-remembered-answers.md）。
// どの設定を使うかは、ここで決める。AI には渡さない。

// NoComparison は、「比べないで」と言われたときの、get_sales の compare の値。言われていないときは Unspecified。
const NoComparison = "off"

// Preferences は、その人の覚えている設定を読み書きする。
type Preferences interface {
	// Of は、userID の人の設定を全部返す。
	Of(ctx context.Context, userID int) ([]preference.Preference, error)
	// Remember は、設定を覚え、番号などを付けて返す。同じ聞き返しへの答えは、上書きする。
	Remember(ctx context.Context, userID int, wanted preference.Preference) (preference.Preference, error)
}

// UsedPreference は、答えに付ける、覚えた設定か、使った設定。
type UsedPreference struct {
	Preference preference.Preference
	Remembered bool // この答えで覚えた。false なら、覚えているものを使った
}

// preferencesOf は、userID の人の設定を読む。読めなければ、覚えていないときと同じ（聞き返す）。
func (s *Service) preferencesOf(ctx context.Context, userID int) []preference.Preference {
	if s.preferences == nil {
		return nil
	}
	found, err := s.preferences.Of(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "覚えている設定を読めません", "error", err)
		return nil
	}
	return found
}

// preferred は、種類が kind の設定。word は、商品の言葉（Product のほかは空）。
func (a asker) preferred(kind preference.Kind, word string) (found preference.Preference, ok bool) {
	i := slices.IndexFunc(a.preferences, func(p preference.Preference) bool { return p.Kind == kind && p.Word == word })
	if i < 0 {
		return found, false
	}
	return a.preferences[i], true
}

// preferredProduct は、kind と word の設定の商品が products にあれば、その商品だけの一覧を返す。
func (a asker) preferredProduct(kind preference.Kind, word string, products []analytics.CatalogProduct) (preference.Preference, []analytics.CatalogProduct) {
	saved, ok := a.preferred(kind, word)
	if !ok {
		return saved, nil
	}
	i := slices.IndexFunc(products, func(p analytics.CatalogProduct) bool { return p.ID == saved.Value.ProductID })
	if i < 0 {
		return saved, nil
	}
	return saved, products[i : i+1]
}

// comparison は、売上の比べ方と、使った設定。比べ方を言われていなければ、ひと月（今月なら、データの最終日まで）の売上のときだけ、本人が選んだ比べ方にする。
func (a asker) comparison(input salesInput, from, to *time.Time, data DataPeriod) (analytics.Comparison, []preference.Preference) {
	if input.Compare == NoComparison {
		return "", nil
	}
	if input.Compare != "" && input.Compare != Unspecified {
		return input.Compare, nil
	}
	saved, ok := a.preferred(preference.Compare, "")
	if !ok || !wholeMonth(from, to, data) || slices.Contains(input.GroupBy, analytics.Month) {
		return "", nil
	}
	return saved.Value.Compare, []preference.Preference{saved}
}

// wholeMonth は、期間が、ちょうどひと月か。データの最後の月は、最終日まででよい。
func wholeMonth(from, to *time.Time, data DataPeriod) bool {
	if from == nil || to == nil {
		return false
	}
	first := analytics.FirstOfMonth(*from)
	return from.Equal(first) && (to.Equal(first.AddDate(0, 1, -1)) || to.Equal(data.Last) && analytics.FirstOfMonth(*to).Equal(first))
}

// use は、答えたときだけ、使った設定を付ける。
func (r *Reply) use(used ...preference.Preference) {
	if r.Outcome != Answered {
		return
	}
	for _, one := range used {
		r.Preferences = append(r.Preferences, UsedPreference{Preference: one})
	}
}

// followComparison は、商品の候補に付いた「本人が選んだ比べ方」を、今の設定に合わせ直す。比べないに戻していれば、比べない。
func (s *Service) followComparison(ctx context.Context, userID int, request GuideRequest) (GuideRequest, []preference.Preference) {
	saved, ok := asker{preferences: s.preferencesOf(ctx, userID)}.preferred(preference.Compare, "")
	request.Compare, request.DefaultCompare = saved.Value.Compare, ok
	if !ok {
		return request, nil
	}
	return request, []preference.Preference{saved}
}

// usable は、decision に使ってよい設定。質問が挙げた商品を、AI が落とすか縮めた予測では、何も使わない
// （覚えた商品の予測を、挙げた商品の予測に見せない。売上は、dropsProduct が断る）。
func (s *Service) usable(ctx context.Context, preferences []preference.Preference, question string, decision Decision) ([]preference.Preference, error) {
	var input struct {
		Product string `json:"product"`
	}
	// 読めない引数は、実行するときに断る
	if decision.Tool != ToolForecast || len(preferences) == 0 || json.Unmarshal(decision.Input, &input) != nil {
		return preferences, nil
	}
	missed, err := s.missesProduct(ctx, question, strings.TrimSpace(input.Product))
	if err != nil || missed {
		return nil, err
	}
	return preferences, nil
}

// fillIn は、切り口や期間を聞き返すはずのとき、覚えた設定があれば、それを当てはめた売上の集計に替える。
// 質問で言われた期間は、そのまま使う。期間が読めないとき・名指しした店舗や商品で絞れないとき・覚えていないときは、聞き返しのまま（ok が false）。
func (s *Service) fillIn(ctx context.Context, who asker, question string, decision Decision, data DataPeriod) (filled Decision, used preference.Preference, ok bool, err error) {
	var input clarifyInput
	if decision.Tool != ToolClarify || !decodeStrict(decision.Input, &input) || (input.Topic != TopicPeriodAndDimension && input.Topic != TopicDimension) {
		return decision, used, false, nil
	}
	kind := input.asks()
	if used, ok = who.preferred(kind, ""); !ok {
		return decision, used, false, nil
	}
	period := input.periodInput
	switch kind {
	case preference.PeriodAndDimension:
		period = periodInput{Period: used.Value.Period}
	case preference.Dimension:
		if !period.given() {
			return decision, used, false, nil // 何の期間かが分からないので、答えられない
		}
	}
	if _, _, readable := period.resolve(data); !readable {
		return decision, used, false, nil
	}
	if period.Period == "" {
		period.Period = Unspecified
	}
	raw, err := json.Marshal(salesInput{GroupBy: used.Value.GroupBy, Compare: Unspecified, periodInput: period})
	if err != nil {
		return decision, used, false, err
	}
	filled = Decision{Tool: ToolSales, Input: raw}
	for _, misses := range []func(context.Context, string, Decision) (bool, error){s.unfiltered, s.dropsProduct} {
		if missed, err := misses(ctx, question, filled); err != nil || missed {
			return decision, used, false, err
		}
	}
	slog.InfoContext(ctx, "聞き返さずに、覚えている設定を当てはめる", "tool", decision.Tool, "input", string(decision.Input), "kind", used.Kind)
	return filled, used, true, nil
}

// learn は、直前の聞き返しに文章で答えたときに、その答えを覚え、答えに付ける。
func (s *Service) learn(ctx context.Context, who asker, previous *Previous, chosen Decision, reply *Reply) {
	if previous == nil || previous.asked == "" || reply.Outcome != Answered {
		return
	}
	// 覚えた切り口や予測の商品で答えたときは、本人が答えたのではない。商品の言葉は、本人が言ったもの
	if slices.ContainsFunc(reply.Preferences, func(p UsedPreference) bool {
		return p.Preference.Kind != preference.Compare && p.Preference.Kind != preference.Product
	}) {
		return
	}
	if answer, ok := answerTo(previous, chosen, *reply); ok {
		s.memorize(ctx, who.userID, answer, reply)
	}
}

// answerTo は、reply が、直前の聞き返しへの答えなら、覚える設定を返す。同じ種類の答えでなければ false。
func answerTo(previous *Previous, chosen Decision, reply Reply) (preference.Preference, bool) {
	answer := preference.Preference{Kind: previous.asked}
	switch previous.asked {
	case preference.Product:
		var asked struct {
			Product string `json:"product"`
		}
		if chosen.Tool != previous.Decision.Tool || json.Unmarshal(previous.Decision.Input, &asked) != nil {
			return answer, false
		}
		product := singleProduct(reply)
		answer.Word, answer.Value.ProductID = strings.TrimSpace(asked.Product), product.ID
		return answer, product.ID != 0 && answer.Word != "" && strings.Contains(product.Name, answer.Word)
	case preference.ForecastProduct:
		answer.Value.ProductID = singleProduct(reply).ID
		return answer, chosen.Tool == ToolForecast && answer.Value.ProductID != 0
	case preference.Dimension, preference.PeriodAndDimension:
		var input salesInput
		if chosen.Tool != ToolSales || !decodeStrict(chosen.Input, &input) || reply.Result == nil || strings.TrimSpace(input.Product) != "" {
			return answer, false
		}
		answer.Value.GroupBy = reply.Result.GroupBy
		if previous.asked == preference.Dimension {
			return answer, true
		}
		if named(input.Period) {
			answer.Value.Period = input.Period
		}
		dated := !named(input.Period) && input.given()
		return answer, !dated && preference.Rememberable(answer.Value.Period)
	}
	return answer, false
}

// singleProduct は、答えが 1 つの商品の売上か予測なら、その商品。違えば、番号が 0。
func singleProduct(reply Reply) analytics.Entity {
	if result, ok := reply.Report.(forecast.Forecast); ok {
		return analytics.Entity{ID: result.Product.ID, Name: result.Product.Name}
	}
	if reply.Result == nil || reply.Result.Filter == nil || len(reply.Result.Filter.Products) != 1 {
		return analytics.Entity{}
	}
	return reply.Result.Filter.Products[0]
}

// memorize は、answer を覚え、答えに付ける。覚えられなくても、答えは返す。
func (s *Service) memorize(ctx context.Context, userID int, answer preference.Preference, reply *Reply) {
	if s.preferences == nil {
		return
	}
	// 利用者が待つのをやめても、覚える
	saved, err := s.preferences.Remember(context.WithoutCancel(ctx), userID, answer)
	if err != nil {
		slog.ErrorContext(ctx, "設定を覚えられません", "error", err)
		return
	}
	reply.Preferences = append(reply.Preferences, UsedPreference{Preference: saved, Remembered: true})
}

// picked は、覚える印の付いた候補の、覚える設定。
func (r GuideRequest) picked() preference.Preference {
	id := r.ProductID
	if r.Topic == GuideSales {
		id = r.ProductIDs[0]
	}
	return preference.Preference{Kind: preference.Product, Word: r.ProductWord, Value: preference.Value{ProductID: id}}
}
