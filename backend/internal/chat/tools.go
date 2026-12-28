package chat

import (
	"bytes"
	"encoding/json"

	"storechat/internal/analytics"
)

// Argument は、道具の引数 1 つの名前と定義（JSON Schema）。
type Argument struct {
	Name   string
	Schema map[string]any
}

// Arguments は、道具の引数の定義。書いた順のまま送る（map にすると、名前の順に並び替わる）。
type Arguments []Argument

// MarshalJSON は、引数を、並んでいる順のオブジェクトにする。
func (a Arguments) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, one := range a {
		name, err := json.Marshal(one.Name)
		if err != nil {
			return nil, err
		}
		schema, err := json.Marshal(one.Schema)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(schema)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// ToolDefinition は、AI に渡す道具 1 つ。引数は、書いた順に並ぶ。
type ToolDefinition struct {
	Name, Description string
	Arguments         Arguments
}

// Required は、引数の名前を並んでいる順に返す。引数は全部必須にする（docs/adr/0008-chat-model.md）。
func (t ToolDefinition) Required() []string {
	required := make([]string, len(t.Arguments))
	for i, one := range t.Arguments {
		required[i] = one.Name
	}
	return required
}

// Tools は、AI に渡す道具の定義。Claude と Gemini で同じものを使う（docs/adr/0036-gemini-local.md）。
func Tools() []ToolDefinition {
	text := func(name, description string) Argument {
		return Argument{name, map[string]any{"type": "string", "description": description}}
	}
	number := func(name, description string) Argument {
		return Argument{name, map[string]any{"type": "integer", "description": description}}
	}
	choice := func(name, description string, values ...string) Argument {
		return Argument{name, map[string]any{"type": "string", "enum": values, "description": description}}
	}
	// get_sales・get_ranking・ask_clarification の期間
	period := choice("period", "「今月」「先月」「直近 4 週」と言われたとき。言われていなければ none",
		Unspecified, string(analytics.ThisMonth), string(analytics.LastMonth), string(analytics.Last4Weeks))
	from := text("from", "年や月を数字で言われたときだけの、最初の日（YYYY-MM-DD）。それ以外は空文字")
	to := text("to", "年や月を数字で言われたときだけの、最後の日（YYYY-MM-DD）。それ以外は空文字")
	// get_inventory・get_customers・get_sales_change の月
	monthPeriod := choice("period", "「今月」「先月」と言われたとき。言われていなければ none",
		Unspecified, string(analytics.ThisMonth), string(analytics.LastMonth))
	month := text("month", "年と月を数字で言われたときだけの YYYY-MM。それ以外は空文字")

	// get_sales・get_ranking・get_inventory・get_customers の店舗（docs/adr/0084-verified-questions.md）
	store := text("store", "質問が挙げた店舗の名前（例: 渋谷店）。その店舗だけで集計する。店舗を言われていないか、2 つ以上なら空文字")

	tool := func(name, description string, args ...Argument) ToolDefinition {
		return ToolDefinition{Name: name, Description: description, Arguments: args}
	}

	return []ToolDefinition{
		tool(ToolSales, "売上額を、選んだ切り口ごとに合計する。商品の名前を挙げられたら、その商品だけで合計する。",
			text("product", "質問が挙げた商品の名前の言葉（例: 牛乳）。商品の名前がなければ空文字"),
			store,
			Argument{"group_by", map[string]any{
				"type":        "array",
				"description": "切り口。product に商品の名前を入れていて、質問に切り口がなければ、空の配列",
				"items":       map[string]any{"type": "string", "enum": []string{"month", "store", "hour", "region", "category", "product"}},
			}},
			period,
			choice("compare", "前の月か、前の年の同じ月と比べるとき。比べ方を言われていなければ none、「比べないで」と言われたら off",
				Unspecified, string(analytics.PreviousMonth), string(analytics.PreviousYear), NoComparison),
			from, to),
		tool(ToolRanking, "商品の売れ筋と死に筋（売上の上位と下位）を出す。",
			store, period, number("n", "上位と下位に並べる数（1〜50）。言われていなければ 10"), from, to),
		tool(ToolInventory, "在庫の回転率・販売率、または欠品が多い商品を出す。",
			choice("report", "turnover は店舗ごとの回転率・販売率、stockouts は欠品が多い商品", ReportTurnover, ReportStockouts),
			store, monthPeriod, month),
		tool(ToolCustomers, "客数・客単価、またはリピート客の割合を出す。",
			choice("report", "spend は店舗ごとの客数・客単価、repeat は地域ごとのリピート率", ReportSpend, ReportRepeat),
			store, monthPeriod, month),
		tool(ToolForecast, "商品の販売数の予測を出す（28 日先まで）。",
			text("product", "商品の名前の言葉（例: 牛乳）。質問に商品がなければ空文字"),
			text("store", "店舗の名前。全店舗なら空文字"),
			number("days", "何日先までか。言われていなければ 28")),
		tool(ToolAccuracy, "予測がどのくらい当たるかを出す。"),
		tool(ToolEvents, "行事（クリスマス・冬至など）の時期だけ扱う商品の、発注の期限と、足りない見込みの数を出す（28 日先までの行事）。",
			text("event", "行事か、その商品の名前の言葉（例: クリスマス、年越しそば）。言われていなければ空文字"),
			text("store", "店舗の名前。言われていなければ空文字")),
		tool(ToolSalesChange, "売上が増えた・減った理由を、前の年の同じ月か前の月と比べて、客数・客単価・店舗・カテゴリ・暦に分けて出す。",
			text("store", "店舗の名前。言われていなければ空文字"),
			choice("compare", "「先月と比べて」「先月より」なら previous_month、「前年」「去年」なら previous_year。言われていなければ none",
				Unspecified, string(analytics.PreviousMonth), string(analytics.PreviousYear)),
			monthPeriod, month),
		tool(ToolStockoutRisk, "これから欠品リスクが高い商品を、商品・理由・店舗・発注の期限のどれかで分けて出す。",
			choice("view", "products はどの商品か、reasons はなぜ切れそうか、stores はどの店舗に多いか、deadlines はいつまでに発注すればよいか。言われていなければ products",
				string(analytics.ByProduct), string(analytics.ByReason), string(analytics.ByStore), string(analytics.ByDeadline)),
			text("store", "店舗の名前。言われていなければ空文字")),
		tool(ToolExplain, "直前の結果の計算方法（条件、使ったデータの範囲、更新日）を説明する。"),
		tool(ToolClarify, "曖昧な質問に、聞き返す。",
			choice("topic", "何を聞き返すか", TopicPeriodAndDimension, TopicDimension), period, from, to),
		tool(ToolRefuse, "答えられない質問は理由を選んで断り、あいさつ・お礼・使い方の質問は案内する。",
			choice("reason", "断る理由か、案内の種類", "greeting", "thanks", "capabilities", "competitor_data", ReasonPeriod, "missing_data", ReasonUnsupported,
				"operation_request", "unrelated_topic", "forbidden_request", "unintelligible", ReasonTooFar)),
	}
}

// ToolsFor は、previous の続きの質問で渡す道具。直前に名指しがあれば、その話の続きかを答える引数を、どの道具にも付ける。
func ToolsFor(previous *Previous) []ToolDefinition {
	tools := Tools()
	if previous == nil || len(previous.Named) == 0 {
		return tools
	}
	same := Argument{SameTarget, map[string]any{"type": "boolean",
		"description": "今の質問が、この会話の話の続きなら true（相手を替えたり広げたりしただけのときも）。今の質問だけで意味が通る、別の質問なら false"}}
	for i := range tools {
		tools[i].Arguments = append(Arguments{same}, tools[i].Arguments...)
	}
	return tools
}
