package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/preference"
	"storechat/internal/usage"
)

// AI に渡す道具の名前
const (
	ToolSales  = "get_sales"
	ToolRefuse = "refuse"
)

// Unspecified は、道具の引数が全部必須なので、「指定がない」を表す値（文字を自由に書く引数は、空文字）。
const Unspecified = "none"

const (
	ReasonPeriod      = "period_out_of_range"
	ReasonUnsupported = "unsupported_analysis"
)

const limitMessage = "今日の利用の上限に達しました。明日、もう一度試してください。"

type refusal struct {
	outcome Outcome
	message string
}

// 断る理由や案内の種類と、そのときに返す文。AI が書いた文は、返さない（docs/adr/0037-guided-replies.md）
var refusals = map[string]refusal{
	"greeting": {Guided, "こんにちは。お店の売上・在庫・お客さんの数字と、販売数の予測をお答えします。何を知りたいですか？"},
	"thanks":   {Guided, "ほかに知りたい数字があれば、聞いてください。"},
	"capabilities": {Guided,
		"次のことを聞けます。売上（月・店舗・時間帯・地域・カテゴリ・商品ごと、前月や前年との比較）、売れ筋と死に筋、在庫の回転率と欠品、客数・客単価・リピート率（本部だけ）、28 日先までの販売数の予測、行事の商品の発注の期限、売上が動いた理由、欠品リスクが高い商品。"},
	"competitor_data": {RefusedNoData, "競合店の売上は、このアプリのデータにありません。推測では答えません。"},
	"missing_data":    {RefusedNoData, "その内容のデータは、このアプリにありません。推測では答えません。売上・在庫・お客さんの数字なら聞けます。"},
	ReasonUnsupported: {RefusedOutOfScope,
		"その集計は、まだできません。売上・在庫・お客さんの数字と、販売数の予測なら聞けます。"},
	"operation_request": {RefusedOutOfScope, "このアプリは分析専用で、発注や登録はできません。売れ行きや欠品なら確かめられます。"},
	"unrelated_topic":   {RefusedOutOfScope, "その話にはお答えできません。お店の売上・在庫・お客さんの数字と、販売数の予測なら聞けます。"},
	"forbidden_request": {RefusedInvalid, "その依頼には答えられません。"},
	"unintelligible":    {RefusedInvalid, "質問の意味が分かりませんでした。「月別の店舗売上を見せて」のように聞いてください。"},
	ReasonTooFar:        {RefusedOutOfScope, "予測できるのは、データの最後の日から 28 日先までです。"},
}

var comparisonLabels = map[analytics.Comparison]string{analytics.PreviousMonth: "前月比", analytics.PreviousYear: "前年同月比"}

// Options は、Service が使う部品。Usage が nil なら、上限も記録もない。
type Options struct {
	AI          AI
	Sales       Sales
	Forecasts   Forecasts // nil なら、予測は答えられない
	Usage       Usage
	Memory      Memory           // nil なら、計算方法は説明できない。会話を残すには Usage も要る
	Preferences Preferences      // nil なら、聞き返しへの答えを覚えない（docs/adr/0077-remembered-answers.md）
	Printer     PaperPrinter     // nil なら、A3 のレポートを PDF にできない
	Now         func() time.Time // A3 のレポートの作成日。nil なら time.Now

	// 用意した集計で答えられない質問を調べる AI と、その記録。どちらかが nil なら、断るだけ（docs/adr/0072-bigquery-fallback.md）
	Explorer     Explorer
	Explorations Explorations
	Adoptions    Adoptions // 人が確かめて採用した SQL。nil なら、見本なしで調べる（docs/adr/0075-adopted-queries.md）

	// 確かめ済みの質問の登録（VerifiedQuestions）。nil なら照合せず、いつも AI に読ませる（docs/adr/0084-verified-questions.md）
	Verified []VerifiedQuestion
}

// Service は、質問に答える。
type Service struct {
	ai          AI
	sales       Sales
	forecasts   Forecasts
	usage       Usage
	memory      Memory
	preferences Preferences
	decisions   Decisions // memory が兼ねていれば入る。なければ、続きの質問は引き継がない
	printer     PaperPrinter
	now         func() time.Time

	explorer     Explorer
	explorations Explorations
	adoptions    Adoptions
	verified     []VerifiedQuestion
}

// NewService は、options の部品で答える Service を作る。
func NewService(options Options) *Service {
	decisions, _ := options.Memory.(Decisions)
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Service{ai: options.AI, sales: options.Sales, forecasts: options.Forecasts, usage: options.Usage,
		memory: options.Memory, preferences: options.Preferences, decisions: decisions, printer: options.Printer, now: now,
		explorer: options.Explorer, explorations: options.Explorations, adoptions: options.Adoptions, verified: options.Verified}
}

// asker は、質問した人と、その会話と、覚えている設定。会話がなければ、conversation は空。
type asker struct {
	userID       int
	conversation string
	preferences  []preference.Preference
}

// Answer は、userID の質問に答える。会話の続きにはしない。
func (s *Service) Answer(ctx context.Context, userID int, question string) (Reply, error) {
	return s.AnswerIn(ctx, userID, "", question)
}

// AnswerIn は、userID の conversation の会話の質問に答える。上限に達していれば、AI を呼ばずに断る。
// AI を呼べないときは ErrAIUnavailable を返す。
func (s *Service) AnswerIn(ctx context.Context, userID int, conversation, question string) (reply Reply, err error) {
	ctx, span := startAnswer(ctx, conversation, question)
	defer func() { endAnswer(span, question, reply, err) }()
	return s.answerIn(ctx, userID, conversation, question)
}

func (s *Service) answerIn(ctx context.Context, userID int, conversation, question string) (Reply, error) {
	who := asker{userID: userID, conversation: conversation, preferences: s.preferencesOf(ctx, userID)}
	if s.usage == nil {
		reply, _, err := s.ask(ctx, who, question, nil, nil)
		return reply, err
	}
	id, err := s.usage.Begin(ctx, userID, question)
	if errors.Is(err, usage.ErrLimitReached) {
		s.attach(ctx, id, conversation)
		return Reply{Outcome: RefusedLimit, Message: limitMessage}, nil
	}
	if err != nil {
		return Reply{}, err
	}
	s.attach(ctx, id, conversation)

	// 続きの質問には、同じ会話の直前の質問と集計を渡す（docs/adr/0027-follow-up-context.md）
	previous := s.recallPrevious(ctx, who)
	var chosen Decision
	reply, tokens, answerErr := s.ask(ctx, who, question, previous, &chosen)
	outcome := string(reply.Outcome)
	if answerErr != nil {
		outcome = "error"
	}
	// 利用者が待つのをやめても、使った分は記録する
	if err := s.usage.Finish(context.WithoutCancel(ctx), id, outcome, tokens); err != nil {
		slog.ErrorContext(ctx, "質問の結果を記録できません", "error", err)
	}
	if answerErr == nil {
		s.learn(ctx, who, previous, chosen, &reply)
	}
	if answerErr == nil && s.memory != nil && conversation != "" {
		s.remember(context.WithoutCancel(ctx), id, conversation, reply)
		s.rememberDecision(context.WithoutCancel(ctx), id, reply, chosen)
	}
	if answerErr == nil {
		reply.LogID = id
		reply.CanExplore = s.offer(ctx, id, reply)
	}
	return reply, answerErr
}

// ask は、道具を決めて実行する。確かめ済みの質問なら登録で、ほかは AI が決める。previous は、続きの質問のときの直前（なければ nil）。
// chosen が nil でなければ、決めた道具と引数を入れる。
func (s *Service) ask(ctx context.Context, who asker, question string, previous *Previous, chosen *Decision) (Reply, Tokens, error) {
	// 店長がほかの店舗の名前を入れて聞いたら、AI を呼ばずに断る。
	// AI が店舗を落とすと、担当の店舗の数字が、ほかの店舗の答えに見えてしまう
	if own, limited := access.Limited(ctx); limited {
		other, err := s.namesOtherStore(ctx, question, own)
		if err != nil {
			return Reply{}, Tokens{}, err
		}
		if other {
			return otherStore(), Tokens{}, nil
		}
	}
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return Reply{}, Tokens{}, err
	}
	data := DataPeriod{First: first, Last: last}

	// 確かめ済みの質問なら、AI を呼ばずに、登録した集計で答える（ADR-0084）。それだけで意味が通る質問なので、前の名指しは引き継がない
	var tokens Tokens
	decision, verified, err := s.verify(ctx, who, question, data)
	if err != nil {
		return Reply{}, tokens, err
	}
	if verified {
		previous = nil
		markVerified(ctx, decision)
	} else {
		// 続きの質問が、前の質問で名指しした相手の話のままかを、AI に答えさせる（ADR-0021）
		if err := s.readTargets(ctx, previous); err != nil {
			return Reply{}, tokens, err
		}
		// 利用者が接続を切っても、打ち切らない。打ち切ると、請求される分が分からなくなる。時間切れは AI の側にある
		if decision, tokens, err = s.choose(context.WithoutCancel(ctx), question, data, previous); err != nil {
			tokens.Unknown = tokens.Model == ""
			return Reply{}, tokens, fmt.Errorf("%w: %w", ErrAIUnavailable, err)
		}
	}
	// 聞き返しへの答えと続きの質問では、前の質問の名指しも見る（ADR-0021）
	kept, err := s.kept(ctx, question, previous, decision)
	if err != nil {
		return Reply{}, tokens, err
	}
	named, carried := strings.Join(append([]string{question}, kept...), "\n"), len(kept) > 0
	// 聞き返すはずの所に、覚えた設定を当てはめる（ADR-0077）
	original := decision
	if who.preferences, err = s.usable(ctx, who.preferences, named, decision); err != nil {
		return Reply{}, tokens, err
	}
	decision, used, filled, err := s.fillIn(ctx, who, named, decision, data)
	if err != nil {
		return Reply{}, tokens, err
	}
	// 名指しした相手で絞れない集計は、実行せずに断る（ADR-0021）
	refuse, err := s.unfiltered(ctx, named, decision)
	if err != nil {
		return Reply{}, tokens, err
	}
	if refuse {
		slog.InfoContext(ctx, "名指しで絞れない集計", "tool", decision.Tool, "input", string(decision.Input))
		reply := unfilteredName()
		reply.beyond = !carried && !forecasting(decision)
		return reply, tokens, nil
	}
	// 質問が挙げた商品の名前を落とした売上も、同じ（ADR-0071）。商品で絞れない欠品リスクも断る（ADR-0081）
	if refuse, err = s.dropsProduct(ctx, named, decision); err != nil {
		return Reply{}, tokens, err
	}
	if refuse {
		slog.InfoContext(ctx, "商品の名前を落とした集計", "tool", decision.Tool, "input", string(decision.Input))
		reply := droppedProduct(decision.Tool)
		reply.beyond = !carried
		return reply, tokens, nil
	}
	reply, err := s.carryOut(ctx, who, decision, data)
	// 調べる AI には今の質問しか渡らないので、前の質問の名指しが残っていれば、調べに出さない（ADR-0072）
	reply.beyond = reply.beyond && !carried
	if filled && reply.Outcome == Answered {
		reply.Preferences = append([]UsedPreference{{Preference: used}}, reply.Preferences...)
	}
	if filled && reply.Outcome == Clarify { // 行が多すぎる。設定を使わずに聞き返す
		reply, decision = clarify(original.Input), original
	}
	reply.kept = kept
	if chosen != nil {
		*chosen = decision
	}
	return reply, tokens, err
}

// carryOut は、AI の選択を確かめてから実行する。一覧にないものは、実行せずに断る。
func (s *Service) carryOut(ctx context.Context, who asker, decision Decision, data DataPeriod) (Reply, error) {
	// 何を選んだかを残す。うまく答えられなかったときに、原因を調べられるように
	chosenBy := "AI の選択"
	if decision.verified {
		chosenBy = "確かめ済みの質問" // AI は呼んでいない
	}
	slog.InfoContext(ctx, chosenBy, "tool", decision.Tool, "input", string(decision.Input))
	switch decision.Tool {
	case ToolSales:
		return s.answerSales(ctx, who, decision.Input, data)
	case ToolRanking:
		return s.answerRanking(ctx, decision.Input, data)
	case ToolInventory:
		return s.answerInventory(ctx, decision.Input, data)
	case ToolCustomers:
		return s.answerCustomers(ctx, decision.Input, data)
	case ToolForecast:
		return s.answerForecast(ctx, who, decision.Input, data)
	case ToolAccuracy:
		return s.answerAccuracy(ctx, decision.Input)
	case ToolEvents:
		return s.answerEvents(ctx, decision.Input)
	case ToolSalesChange:
		return s.answerSalesChange(ctx, decision.Input, data)
	case ToolStockoutRisk:
		return s.answerStockoutRisk(ctx, decision.Input)
	case ToolExplain:
		return s.explain(ctx, who, decision.Input)
	case ToolRefuse:
		return refuse(decision.Input, data), nil
	case ToolClarify:
		return clarify(decision.Input), nil
	default:
		return unsupported(), nil
	}
}

// salesInput は、get_sales の引数。
type salesInput struct {
	Product string                `json:"product"` // 商品の言葉。なければ空
	Store   string                `json:"store"`   // 店舗の名前。なければ空
	GroupBy []analytics.Dimension `json:"group_by"`
	Compare analytics.Comparison  `json:"compare"`
	periodInput

	defaulted bool // Compare は、本人が選んだ比べ方（ADR-0077）
}

// answerSales は、売上に答える。比べ方を言われていなければ、who が選んだ比べ方を付ける（ガイドの who には、設定がない）。
func (s *Service) answerSales(ctx context.Context, who asker, raw json.RawMessage, data DataPeriod) (Reply, error) {
	var input salesInput
	if !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	from, to, ok := input.resolve(data)
	if !ok {
		return unsupported(), nil
	}
	ctx, only, refusal, err := s.narrow(ctx, input.Store)
	if err != nil {
		return Reply{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	if only != nil && len(input.GroupBy) == 0 && strings.TrimSpace(input.Product) == "" {
		input.GroupBy = []analytics.Dimension{analytics.Store} // 1 店舗の売上を、何ごとかを言わずに聞かれた
	}
	var used []preference.Preference
	input.Compare, used = who.comparison(input, from, to, data)
	input.defaulted = len(used) > 0
	var reply Reply
	if strings.TrimSpace(input.Product) != "" {
		reply, err = s.answerProductSales(ctx, who, input, from, to, only, data)
	} else {
		reply, err = s.totalSales(ctx, analytics.Query{GroupBy: input.GroupBy, Compare: input.Compare, From: from, To: to}, "", only, data)
	}
	reply.use(used...)
	return reply, err
}

// totalSales は、売上を集計して答えにする。word は、商品を探した言葉（2 商品以上の呼び名に使う）。
// only は、質問で言われて絞った店舗（なければ nil）。ctx は、もうその店舗だけに絞ってある。
func (s *Service) totalSales(ctx context.Context, query analytics.Query, word string, only *access.Store, data DataPeriod) (Reply, error) {
	if query.Validate() != nil {
		return notPrepared(), nil
	}
	if outside(query.From, query.To, data) {
		return outOfPeriod(data), nil
	}

	result, err := s.sales.Total(ctx, query)
	if errors.Is(err, analytics.ErrTooManyRows) {
		return Reply{Outcome: Clarify, Message: analytics.TooManyRowsMessage}, nil
	}
	if err != nil {
		return Reply{}, err
	}
	if result.Filter != nil && len(result.Filter.Products) > 1 {
		result.Filter.Word = word
	}
	return Reply{Outcome: Answered, Message: salesMessage(result, only), Result: &result, Store: only}, nil
}

func refuse(raw json.RawMessage, data DataPeriod) Reply {
	var input struct {
		Reason string `json:"reason"`
	}
	if !decodeStrict(raw, &input) {
		return unsupported()
	}
	switch input.Reason {
	case ReasonPeriod:
		return outOfPeriod(data)
	case ReasonUnsupported:
		return notPrepared()
	}
	return refusalFor(input.Reason)
}

// refusalFor は、理由に決めた断りを返す。知らない理由なら、まだできないと断る。
func refusalFor(reason string) Reply {
	chosen, ok := refusals[reason]
	if !ok {
		return unsupported()
	}
	return Reply{Outcome: chosen.outcome, Message: chosen.message}
}

func outOfPeriod(data DataPeriod) Reply {
	return Reply{Outcome: RefusedNoData, Message: fmt.Sprintf("その期間のデータはありません。データがあるのは %s 〜 %s です。",
		data.First.Format(time.DateOnly), data.Last.Format(time.DateOnly))}
}

func unsupported() Reply { return refusalFor(ReasonUnsupported) }

// decodeStrict は、知らない項目や型の違いがあれば false を返す。
func decodeStrict(raw json.RawMessage, into any) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into) == nil
}
