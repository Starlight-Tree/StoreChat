package chat

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"storechat/internal/analytics"
	"storechat/internal/forecast"
	"storechat/internal/preference"
)

// 確かめ済みの質問（docs/adr/0084-verified-questions.md）。
// 画面のボタンが送る文と、同じ文を打ち込んだ質問は、AI に読ませずに、ここで道具と引数にする。答えは作らない（AI が選んだときと同じ関数が作る）。
// 文の全体が合ったときだけ使い、少しでも違えば AI に読ませる。ボタンの文は testdata/button-questions.json で、画面のテストと同じ表を確かめる。

// saidPeriod は、質問の文が言った期間の種類。
type saidPeriod int

const (
	noPeriod     saidPeriod = iota // 言われていない
	numbered                       // 「2026 年 11 月」
	thisMonth                      // 「今月」
	lastMonth                      // 「先月」
	last12Months                   // 「直近 12 か月」
)

// anyMonth は、月を当てはめる所のある質問が、受け取る期間。
var anyMonth = []saidPeriod{noPeriod, numbered, thisMonth, lastMonth}

// said は、質問の文から取り出した言葉。
type said struct {
	period  saidPeriod
	month   time.Time // numbered の月の 1 日
	store   string    // DB の店舗の名前。言われていなければ空
	product string    // 商品の言葉（予測だけ）
	chosen  bool      // 本人が、ひと月の売上の比べ方を選んである（docs/adr/0077-remembered-answers.md）
}

// storeRule は、質問の文に、店舗を当てはめる所があるか。
type storeRule int

const (
	noStoreSlot   storeRule = iota // 店舗を言われたら、別の質問
	storeOptional                  // 言われなくてもよい
	storeRequired                  // 言われたときだけ
)

// VerifiedQuestion は、確かめ済みの質問 1 つ。
type VerifiedQuestion struct {
	texts   []string // 質問の文から、月・店舗・商品を除いた残り。2 つ目からは、前の文と、意味が 1 つに決まる言い換え（会話の続きにも読める短い文は、入れない）
	periods []saidPeriod
	store   storeRule
	product bool // 文の頭に「<商品>の、」が付く
	tool    string
	input   func(s said, data DataPeriod) any // 道具の引数
	example string                            // AI に見せる見本の文。<月> は、データの最後の月になる。空なら見せない
}

// VerifiedQuestions は、確かめ済みの質問の全部。
func VerifiedQuestions() []VerifiedQuestion {
	// 前年の同じ月と比べた売上
	againstLastYear := func(dimension analytics.Dimension) func(said, DataPeriod) any {
		return func(s said, data DataPeriod) any { return s.sales(data, analytics.PreviousYear, dimension) }
	}
	risk := func(view analytics.StockoutView) func(said, DataPeriod) any {
		return func(s said, _ DataPeriod) any { return stockoutInput{View: view, Store: s.store} }
	}
	return []VerifiedQuestion{
		{
			// 減ったか増えたかは、集計が答える
			texts:   []string{"売上が、前年の同じ月より減ったのはなぜ？", "売上が、前年の同じ月より増えたのはなぜ？"},
			periods: anyMonth, store: storeOptional, tool: ToolSalesChange,
			input: func(s said, _ DataPeriod) any {
				return changeInput{Store: s.store, Compare: analytics.PreviousYear, Period: s.relative(), Month: s.monthText()}
			},
			example: "<月>の売上が、前年の同じ月より減ったのはなぜ？",
		},
		{
			texts:   []string{"店舗別の売上を、前年の同じ月と比べて"},
			periods: anyMonth, tool: ToolSales, input: againstLastYear(analytics.Store),
			example: "<月>の店舗別の売上を、前年の同じ月と比べて",
		},
		{
			// 比べる相手を言っていないので、本人が選んだ比べ方があれば、それで比べる
			texts:   []string{"売上が減ったのはどの店舗？"},
			periods: anyMonth, tool: ToolSales,
			input: func(s said, data DataPeriod) any { return s.sales(data, s.usualCompare(), analytics.Store) },
		},
		{
			texts:   []string{"カテゴリ別の売上を、前年の同じ月と比べて"},
			periods: anyMonth, store: storeOptional, tool: ToolSales, input: againstLastYear(analytics.Category),
		},
		{
			texts:   []string{"時間帯別の売上を、前年の同じ月と比べて"},
			periods: anyMonth, store: storeOptional, tool: ToolSales, input: againstLastYear(analytics.Hour),
		},
		{
			texts:   []string{"売上を、前年の同じ月と比べて"},
			periods: anyMonth, store: storeRequired, tool: ToolSales, input: againstLastYear(analytics.Store),
			example: "<月>の渋谷店の売上を、前年の同じ月と比べて",
		},
		{
			texts:   []string{"月別の売上を見せて"},
			periods: []saidPeriod{last12Months}, store: storeOptional, tool: ToolSales,
			input: func(s said, data DataPeriod) any {
				return s.sales(data, Unspecified, analytics.Month)
			},
			example: "直近 12 か月の、月別の売上を見せて",
		},
		{
			texts:   []string{"月別の店舗売上を見せて"},
			periods: []saidPeriod{noPeriod}, tool: ToolSales,
			input: func(s said, data DataPeriod) any {
				return s.sales(data, Unspecified, analytics.Month, analytics.Store)
			},
		},
		{
			// 「先月と比べて」の先月は、今月から見た月なので、ほかの月には当てない
			texts:   []string{"時間帯別の売上は、先月と比べてどう？"},
			periods: []saidPeriod{thisMonth}, store: storeOptional, tool: ToolSales,
			input: func(s said, data DataPeriod) any {
				return s.sales(data, analytics.PreviousMonth, analytics.Hour)
			},
		},
		{
			texts:   []string{"売れ筋と死に筋の上位 10 件を教えて"},
			periods: anyMonth, store: storeOptional, tool: ToolRanking,
			input: func(s said, _ DataPeriod) any {
				n := defaultRankingSize
				return rankingInput{Store: s.store, N: &n, periodInput: s.dates()}
			},
			example: "<月>の渋谷店の売れ筋と死に筋の上位 10 件を教えて",
		},
		{
			texts:   []string{"欠品が多い商品を教えて"},
			periods: anyMonth, store: storeOptional, tool: ToolInventory,
			input:   func(s said, _ DataPeriod) any { return s.monthly(ReportStockouts) },
			example: "<月>に欠品が多い商品を教えて",
		},
		{
			texts:   []string{"客数と客単価を教えて"},
			periods: anyMonth, store: storeOptional, tool: ToolCustomers,
			input:   func(s said, _ DataPeriod) any { return s.monthly(ReportSpend) },
			example: "<月>の渋谷店の客数と客単価を教えて",
		},
		{
			texts:   []string{"リピート客の割合は、地域ごとにどう違う？"},
			periods: anyMonth, tool: ToolCustomers,
			input: func(s said, _ DataPeriod) any { return s.monthly(ReportRepeat) },
		},
		{
			texts:   []string{"これから 4 週間の販売数の予測を見せて", "これから 4 週間の売上の予測を見せて"},
			periods: []saidPeriod{noPeriod}, store: storeOptional, product: true, tool: ToolForecast,
			input: func(s said, _ DataPeriod) any {
				days := forecast.MaxHorizon
				return forecastInput{Product: s.product, Store: s.store, Days: &days}
			},
			example: "牛乳の、これから 4 週間の販売数の予測を見せて",
		},
		{
			texts:   []string{"欠品リスクが高い商品は？"},
			periods: []saidPeriod{noPeriod}, store: storeOptional, tool: ToolStockoutRisk, input: risk(analytics.ByProduct),
		},
		{
			texts:   []string{"欠品リスクが高いのはなぜ？"},
			periods: []saidPeriod{noPeriod}, store: storeOptional, tool: ToolStockoutRisk, input: risk(analytics.ByReason),
			example: "欠品リスクが高いのはなぜ？",
		},
		{
			texts:   []string{"欠品リスクが高い商品は、どの店舗に多い？"},
			periods: []saidPeriod{noPeriod}, tool: ToolStockoutRisk, input: risk(analytics.ByStore),
		},
		{
			texts:   []string{"欠品リスクが高い商品は、いつまでに発注すればいい？"},
			periods: []saidPeriod{noPeriod}, store: storeOptional, tool: ToolStockoutRisk, input: risk(analytics.ByDeadline),
		},
	}
}

// relative は、「今月」「先月」と言われたときの、道具の period。
func (s said) relative() analytics.RelativePeriod {
	switch s.period {
	case thisMonth:
		return analytics.ThisMonth
	case lastMonth:
		return analytics.LastMonth
	}
	return Unspecified
}

// monthText は、数字で言われた月の、道具の month。
func (s said) monthText() string {
	if s.period != numbered {
		return ""
	}
	return s.month.Format("2006-01")
}

// usualCompare は、比べる相手を言われていないときの、道具の compare。本人が比べ方を選んでいれば、集計に任せる（ひと月の売上のときだけ効く）。
func (s said) usualCompare() analytics.Comparison {
	if s.chosen && s.period != noPeriod {
		return Unspecified
	}
	return analytics.PreviousYear
}

// dates は、道具の period・from・to。
func (s said) dates() periodInput {
	if s.period != numbered {
		return periodInput{Period: s.relative()}
	}
	return periodInput{Period: Unspecified, From: s.month.Format(time.DateOnly), To: s.month.AddDate(0, 1, -1).Format(time.DateOnly)}
}

func (s said) sales(data DataPeriod, compare analytics.Comparison, groupBy ...analytics.Dimension) salesInput {
	dates := s.dates()
	if s.period == last12Months {
		month := analytics.FirstOfMonth(data.Last)
		dates = periodInput{Period: Unspecified, From: month.AddDate(0, -11, 0).Format(time.DateOnly), To: month.AddDate(0, 1, -1).Format(time.DateOnly)}
	}
	return salesInput{Store: s.store, GroupBy: groupBy, Compare: compare, periodInput: dates}
}

func (s said) monthly(report string) monthlyInput {
	return monthlyInput{Report: report, Store: s.store, Period: s.relative(), Month: s.monthText()}
}

const ignoredMarks = "、。・？！?!「」"

var (
	// 文の終わりから除く言葉。「〜は？」と「〜を教えて」は、同じ質問とみなす
	politeEndings = []string{"ください", "下さい", "見せて", "教えて", "を", "は"}
	saidNumbered  = regexp.MustCompile(`^(\d{4})年(\d{1,2})月(?:の|に)?`)
	saidRelative  = map[string]saidPeriod{"今月": thisMonth, "先月": lastMonth, "直近12か月": last12Months}
)

// plain は、空白・句読点・全角半角の違いを除いた文。
func plain(text string) string {
	var out strings.Builder
	runes := []rune(norm.NFKC.String(text))
	for i, r := range runes {
		// 「1.5L」の小数点と「1,000」の区切りは残す
		inNumber := (r == '.' || r == ',') && i+1 < len(runes) && unicode.IsDigit(runes[i+1])
		if unicode.IsSpace(r) || strings.ContainsRune(ignoredMarks, r) || (r == '.' || r == ',') && !inNumber {
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

// normalized は、plain から、終わりの「見せて」「教えて」なども除いた文。
func normalized(text string) string {
	rest := plain(text)
	for cut := true; cut; {
		cut = false
		for _, ending := range politeEndings {
			var found bool
			if rest, found = strings.CutSuffix(rest, ending); found {
				cut = true
			}
		}
	}
	return rest
}

// cutPeriod は、文の頭の期間を取り出す。無いか、暦に無い月なら ok が false。
func cutPeriod(text string) (period saidPeriod, month time.Time, rest string, ok bool) {
	if found := saidNumbered.FindStringSubmatch(text); found != nil {
		year, _ := strconv.Atoi(found[1])
		number, _ := strconv.Atoi(found[2])
		if number < 1 || number > 12 {
			return noPeriod, month, text, false
		}
		return numbered, time.Date(year, time.Month(number), 1, 0, 0, 0, 0, time.UTC), text[len(found[0]):], true
	}
	for word, period := range saidRelative {
		if rest, found := strings.CutPrefix(text, word); found {
			return period, month, cutParticle(rest, "の", "に"), true
		}
	}
	return noPeriod, month, text, false
}

// cutStore は、文の頭の店舗の名前を取り出す。names は、DB の名前。
func cutStore(text string, names []string) (name, rest string, ok bool) {
	for _, name := range names {
		if rest, found := strings.CutPrefix(text, plain(name)); found {
			return name, cutParticle(rest, "の", "で"), true
		}
	}
	return "", text, false
}

func cutParticle(text string, particles ...string) string {
	for _, particle := range particles {
		if rest, found := strings.CutPrefix(text, particle); found {
			return rest
		}
	}
	return text
}

// matchVerified は、質問の文を登録と照らす。chosen は、本人が比べ方を選んであるか。stores は、DB の店舗の名前。product は、商品の言葉を DB の商品名に合う言葉に直す（無ければ空）。
// 文の全体が合わなければ、ok が false。
func matchVerified(registered []VerifiedQuestion, question string, chosen bool, data DataPeriod, stores []string, product func(word string) (string, error)) (decision Decision, ok bool, err error) {
	rest := normalized(question)
	s := said{chosen: chosen}
	// 月と店舗は、どちらが先でもよく、1 回ずつ
	for {
		if s.period == noPeriod {
			if period, month, after, found := cutPeriod(rest); found {
				s.period, s.month, rest = period, month, after
				continue
			}
		}
		if s.store == "" {
			if name, after, found := cutStore(rest, stores); found {
				s.store, rest = name, after
				continue
			}
		}
		break
	}
	for _, one := range registered {
		if !slices.Contains(one.periods, s.period) || s.store != "" && one.store == noStoreSlot || s.store == "" && one.store == storeRequired {
			continue
		}
		for _, text := range one.texts {
			if !one.product {
				if rest == normalized(text) {
					return one.decide(s, data)
				}
				continue
			}
			word, found := strings.CutSuffix(rest, "の"+normalized(text))
			if !found || word == "" || strings.Contains(word, "の") {
				continue
			}
			if s.product, err = product(word); err != nil || s.product == "" {
				return Decision{}, false, err
			}
			return one.decide(s, data)
		}
	}
	return Decision{}, false, nil
}

func (q VerifiedQuestion) decide(s said, data DataPeriod) (Decision, bool, error) {
	raw, err := json.Marshal(q.input(s, data))
	return Decision{Tool: q.tool, Input: raw, verified: true}, err == nil, err
}

// verify は、確かめ済みの質問なら、登録した道具と引数を返す。登録に無ければ、ok が false（AI に読ませる）。
func (s *Service) verify(ctx context.Context, who asker, question string, data DataPeriod) (decision Decision, ok bool, err error) {
	if len(s.verified) == 0 {
		return Decision{}, false, nil
	}
	stores, err := s.sales.Stores(ctx)
	if err != nil {
		return Decision{}, false, err
	}
	_, chosen := who.preferred(preference.Compare, "")
	names := make([]string, len(stores))
	for i, store := range stores {
		names[i] = store.Name
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(len(b), len(a)) }) // 長い名前から探す
	return matchVerified(s.verified, question, chosen, data, names, func(word string) (string, error) { return s.productWord(ctx, word) })
}

// productWord は、空白などを除いた商品の言葉 word を、DB の商品名に合う言葉に直す。当てはまる商品がなければ空
// （「渋谷店の、これから…」のように、商品でない言葉が入った文は、AI に読ませる）。
func (s *Service) productWord(ctx context.Context, word string) (string, error) {
	products, err := s.sales.Products(ctx)
	if err != nil {
		return "", err
	}
	for _, product := range products {
		if plain(product.Name) == word {
			return product.Name, nil
		}
	}
	if len(matchProducts(products, word).products) > 0 {
		return word, nil
	}
	return "", nil
}

// verifiedExamples は、AI に見せる、登録した質問と、道具と引数の見本。1 行に 1 つ。
func verifiedExamples(data DataPeriod) string {
	month := fmt.Sprintf("%d 年 %d 月", data.Last.Year(), data.Last.Month())
	var out strings.Builder
	for _, one := range VerifiedQuestions() {
		if one.example == "" {
			continue
		}
		question := strings.ReplaceAll(one.example, "<月>", month)
		// 見本の店舗と商品は、ほかの例と同じ言葉
		decision, ok, err := matchVerified([]VerifiedQuestion{one}, question, false, data, []string{"渋谷店"}, func(word string) (string, error) { return word, nil })
		if err != nil || !ok {
			continue // 見本の文は、登録した文で作るので、起きない（T-717 が数を確かめる）
		}
		fmt.Fprintf(&out, "- 「%s」 → %s %s\n", question, decision.Tool, inToolOrder(decision))
	}
	return out.String()
}

// inToolOrder は、引数を、道具の定義の順に並べた JSON。AI に、書く順のまま見せる。
func inToolOrder(decision Decision) string {
	tools := Tools()
	i := slices.IndexFunc(tools, func(tool ToolDefinition) bool { return tool.Name == decision.Tool })
	values := map[string]json.RawMessage{}
	if i < 0 || json.Unmarshal(decision.Input, &values) != nil {
		return string(decision.Input)
	}
	var out bytes.Buffer
	for _, name := range tools[i].Required() {
		if out.Len() > 0 {
			out.WriteByte(',')
		}
		fmt.Fprintf(&out, "%q:%s", name, values[name])
	}
	return "{" + out.String() + "}"
}
