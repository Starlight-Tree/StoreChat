package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/preference"
)

// 商品を名指しした売上と、商品の候補（docs/adr/0071-product-sales.md）。
// AI は質問から商品の言葉を取り出すだけで、どの商品かは、ここで DB の商品名と照らして決める。

const productNotFound = "その名前の商品は見つかりません。「牛乳の売上は？」のように聞いてください。"

// 候補に並べる行の上限（合計を含む）
const maxChoices = 10

// Choices は、商品の候補。聞き返しか、答えに付く。
type Choices struct {
	Title       string // 見出し
	AmountLabel string // 売上の列の見出し
	Items       []Choice
	More        int // 上限を超えて、Items に入らなかった商品の数
}

// Choice は、候補の 1 つ。選ぶと、Request をガイドに送る。
type Choice struct {
	Label       string
	Total       bool // 当てはまる商品の合計
	SalesAmount int64
	Question    string
	Request     GuideRequest
}

// matched は、言葉に当てはまる商品。
type matched struct {
	word     string
	products []analytics.CatalogProduct // 名前に word を含む商品
	exact    int                        // 名前がちょうど word の商品の番号。なければ 0
}

// matchProducts は、名前に word を含む商品を探す。
func matchProducts(all []analytics.CatalogProduct, word string) matched {
	found := matched{word: strings.TrimSpace(word)}
	if found.word == "" {
		return found
	}
	for _, product := range all {
		if !strings.Contains(product.Name, found.word) {
			continue
		}
		found.products = append(found.products, product)
		if product.Name == found.word {
			found.exact = product.ID
		}
	}
	return found
}

// single は、聞かずに 1 つに決まる商品。決まらなければ 0。
func (m matched) single() int {
	if m.exact == 0 && len(m.products) == 1 {
		return m.products[0].ID
	}
	return m.exact
}

func (m matched) ids() []int { return productIDs(m.products) }

// asked は、どの商品かを聞き返す文。
func (m matched) asked() string {
	return fmt.Sprintf("「%s」に当てはまる商品が %d つあります。どれを見ますか？", m.word, len(m.products))
}

// exactNote は、ちょうどの名前で決めたときの、決め方の 1 行。ほかに当てはまる商品がなければ、空。
func (m matched) exactNote() string {
	if m.exact == 0 || len(m.products) == 1 {
		return ""
	}
	return "名前がちょうど「" + m.word + "」の商品で答えました。"
}

func productIDs(products []analytics.CatalogProduct) []int {
	ids := make([]int, len(products))
	for i, product := range products {
		ids[i] = product.ID
	}
	return ids
}

func sameCategory(products []analytics.CatalogProduct) bool {
	return !slices.ContainsFunc(products, func(p analytics.CatalogProduct) bool { return p.CategoryID != products[0].CategoryID })
}

// answerProductSales は、商品を名指しした売上に答える。切り口と期間がなければ、既定を入れる。only は、質問で言われて絞った店舗（なければ nil）。
func (s *Service) answerProductSales(ctx context.Context, who asker, input salesInput, from, to *time.Time, only *access.Store, data DataPeriod) (Reply, error) {
	all, err := s.sales.Products(ctx)
	if err != nil {
		return Reply{}, err
	}
	found := matchProducts(all, input.Product)
	if len(found.products) == 0 {
		return noData(productNotFound), nil
	}
	// 商品別を頼まれたら、当てはまる商品を全部並べる
	listed := slices.Contains(input.GroupBy, analytics.Product)
	request := GuideRequest{Topic: GuideSales, GroupBy: input.GroupBy, Compare: input.Compare, DefaultCompare: input.defaulted, ProductWord: found.word}
	if only != nil {
		request.StoreID = &only.ID
	}
	if len(request.GroupBy) == 0 {
		request.GroupBy = []analytics.Dimension{analytics.Month}
		if request.Compare != "" {
			request.GroupBy = []analytics.Dimension{analytics.Product} // 比べるときは、月の切り口を使えない
		}
	}
	switch {
	case named(input.Period):
		request.Period = input.Period
	case from != nil:
		request.From, request.To = from, to
	case request.Compare != "":
		request.Period = analytics.ThisMonth
	default:
		request.Period = analytics.Last3Months
	}

	// いくつも当てはまるときに、覚えている商品（ADR-0077）
	saved, preferred := who.preferredProduct(preference.Product, found.word, found.products)
	remembered := false
	switch single := found.single(); {
	case listed:
		request.ProductIDs = found.ids()
	case single != 0:
		request.ProductIDs = []int{single}
	case sameCategory(found.products):
		request.ProductIDs = found.ids()
	case len(preferred) > 0:
		request.ProductIDs, remembered = productIDs(preferred), true
	default:
		// 条件が合わなければ、聞き返す前に断る
		query, err := request.salesQuery(data)
		query.ProductIDs = found.ids()
		if err != nil || query.Validate() != nil {
			return notPrepared(), nil
		}
		if outside(query.From, query.To, data) {
			return outOfPeriod(data), nil
		}
		choices, err := s.salesChoices(ctx, found, request, only, data)
		return Reply{Outcome: Clarify, Message: found.asked(), Choices: choices, asked: preference.Product}, err
	}

	reply, err := s.chosenSales(ctx, request, only, data)
	if err != nil || reply.Outcome != Answered || listed {
		return reply, err
	}
	if remembered {
		reply.use(saved)
	} else if len(request.ProductIDs) == 1 {
		reply.Note = found.exactNote()
	} else if request.totals() {
		reply.Note = fmt.Sprintf("「%s」という名前の商品は無いので、名前に含む %d 商品を合計しました。", found.word, len(found.products))
	}
	reply.Choices, err = s.salesChoices(ctx, found, request, only, data)
	return reply, err
}

// chosenSales は、request の商品で絞った売上の答え。
func (s *Service) chosenSales(ctx context.Context, request GuideRequest, only *access.Store, data DataPeriod) (Reply, error) {
	query, err := request.salesQuery(data)
	if err != nil {
		return notPrepared(), nil
	}
	return s.totalSales(ctx, query, request.ProductWord, only, data)
}

// totals は、選んだ商品を合計した売上か（2 商品以上で、商品別に並べない）。
func (r GuideRequest) totals() bool {
	return len(r.ProductIDs) > 1 && !slices.Contains(r.GroupBy, analytics.Product)
}

// salesChoices は、request の答えに付ける、ほかの商品の候補。request の商品が決まっていなければ、当てはまる全部。候補がなければ nil。
// only があれば、横の売上も、選んだあとの答えも、その店舗だけ。
func (s *Service) salesChoices(ctx context.Context, found matched, request GuideRequest, only *access.Store, data DataPeriod) (*Choices, error) {
	listed := slices.Contains(request.GroupBy, analytics.Product)
	if listed && len(request.ProductIDs) > 1 {
		return nil, nil // もう全部並んでいる
	}
	query, err := request.salesQuery(data)
	if err != nil {
		return nil, err
	}
	picked := 0
	title := "売上の多い順"
	switch len(request.ProductIDs) {
	case 0:
	case 1:
		picked, title = request.ProductIDs[0], "ほかの「"+found.word+"」"
	default:
		title = "商品ごとに見る"
	}
	period := request.periodText()
	if only != nil {
		period = only.Name + "・" + period
	}
	choose := func(label string, ids ...int) (string, GuideRequest) {
		next := request
		next.ProductIDs = ids
		next.Remember = len(request.ProductIDs) == 0 // 聞き返しの候補だけ、選ぶと覚える
		if only != nil {
			label = only.Name + "の" + label
		}
		return next.question(label), next
	}
	// 合計を出すのは、カテゴリが同じで、商品別に並べないときだけ
	withTotal := picked != 0 && !listed && sameCategory(found.products)
	return s.choices(ctx, found, picked, withTotal, nil, title, period, query.From, query.To, choose)
}

// forecastChoices は、予測の答えに付ける、ほかの商品の候補。picked が 0 なら、当てはまる全部。store は、店舗の名前（全店舗なら空）。
// 予測は商品ごとなので、合計は出さない。横の売上は、いつも直近 3 か月で、店舗を選んでいれば、その店舗のもの。
func (s *Service) forecastChoices(ctx context.Context, found matched, picked int, request GuideRequest, store string, data DataPeriod) (*Choices, error) {
	from, to, err := analytics.ResolvePeriod(analytics.Last3Months, data.Last)
	if err != nil {
		return nil, err
	}
	title := "売上の多い順"
	if picked != 0 {
		title = "ほかの「" + found.word + "」"
	}
	period := guidePeriods[analytics.Last3Months]
	if store != "" {
		period = store + "・" + period
	}
	choose := func(label string, ids ...int) (string, GuideRequest) {
		next := request
		next.ProductID = ids[0]
		next.Remember = picked == 0 // 聞き返しの候補だけ、選ぶと覚える
		if store != "" {
			label = store + "の" + label
		}
		return next.question(label), next
	}
	return s.choices(ctx, found, picked, false, request.StoreID, title, period, &from, &to, choose)
}

// choices は、picked を除いた商品の候補を、from から to の売上の多い順に作る。storeID があれば、その店舗の売上だけを使う。
// choose は、商品を選んだときの質問の文と条件。
func (s *Service) choices(ctx context.Context, found matched, picked int, withTotal bool, storeID *int, title, period string, from, to *time.Time,
	choose func(label string, ids ...int) (string, GuideRequest)) (*Choices, error) {
	if len(found.products) == 1 && picked != 0 {
		return nil, nil
	}
	groupBy := []analytics.Dimension{analytics.Product}
	if storeID != nil {
		groupBy = append(groupBy, analytics.Store)
	}
	result, err := s.sales.Total(ctx, analytics.Query{GroupBy: groupBy, From: from, To: to, ProductIDs: found.ids()})
	if err != nil {
		return nil, err
	}
	amounts := make(map[int]int64, len(result.Rows)) // 売れていない商品は、行がない
	var sum int64
	for _, row := range result.Rows {
		if storeID != nil && row.StoreID != *storeID {
			continue
		}
		amounts[row.ProductID] = row.SalesAmount
		sum += row.SalesAmount
	}
	var items []Choice
	if withTotal {
		label := analytics.ProductFilter{Word: found.word, Products: make([]analytics.Entity, len(found.products))}.Label()
		question, request := choose(label, found.ids()...)
		items = append(items, Choice{Label: label + "の合計", Total: true, SalesAmount: sum, Question: question, Request: request})
	}
	sorted := slices.Clone(found.products)
	slices.SortStableFunc(sorted, func(a, b analytics.CatalogProduct) int { return cmp.Compare(amounts[b.ID], amounts[a.ID]) })
	for _, product := range sorted {
		if product.ID == picked {
			continue
		}
		question, request := choose(product.Name, product.ID)
		items = append(items, Choice{Label: product.Name, SalesAmount: amounts[product.ID], Question: question, Request: request})
	}
	shown := min(len(items), maxChoices)
	return &Choices{Title: title, AmountLabel: "売上（" + period + "）", Items: items[:shown], More: len(items) - shown}, nil
}

// guideProductSales は、ガイドで選んだ商品の売上に答える。label は、商品の呼び名（質問の文に使う）。
func (s *Service) guideProductSales(ctx context.Context, r GuideRequest, data DataPeriod) (reply Reply, label string, err error) {
	ctx, only, err := s.narrowToID(ctx, r.StoreID)
	if err != nil {
		return Reply{}, "", err
	}
	all, err := s.sales.Products(ctx)
	if err != nil {
		return Reply{}, "", err
	}
	chosen := slices.DeleteFunc(slices.Clone(all), func(p analytics.CatalogProduct) bool { return !slices.Contains(r.ProductIDs, p.ID) })
	if len(chosen) != len(r.ProductIDs) {
		return Reply{}, "", ErrGuideNotFound
	}
	if slices.ContainsFunc(chosen, func(p analytics.CatalogProduct) bool { return !strings.Contains(p.Name, r.ProductWord) }) {
		return Reply{}, "", invalidGuide("商品の名前に、その言葉がありません")
	}
	if r.totals() && !sameCategory(chosen) {
		return Reply{}, "", invalidGuide("カテゴリの違う商品は、合計しません")
	}
	if reply, err = s.chosenSales(ctx, r, only, data); err != nil || reply.Outcome != Answered {
		return reply, "", err
	}
	if r.ProductWord != "" {
		if reply.Choices, err = s.salesChoices(ctx, matchProducts(all, r.ProductWord), r, only, data); err != nil {
			return Reply{}, "", err
		}
	}
	label = reply.Result.Filter.Label()
	if only != nil {
		label = only.Name + "の" + label
	}
	return reply, label, nil
}

// narrowToID は、番号が id の店舗だけを見る context と、その店舗を返す。id が nil なら、ctx のままで、店舗は nil。
// 店長がほかの店舗を選んだら access.ErrForbidden、ない店舗なら ErrGuideNotFound。
func (s *Service) narrowToID(ctx context.Context, id *int) (context.Context, *access.Store, error) {
	if id == nil {
		return ctx, nil, nil
	}
	if own, limited := access.Limited(ctx); limited && own.ID != *id {
		return ctx, nil, access.ErrForbidden
	}
	stores, err := s.sales.Stores(ctx)
	if err != nil {
		return ctx, nil, err
	}
	i := slices.IndexFunc(stores, func(store analytics.Entity) bool { return store.ID == *id })
	if i < 0 {
		return ctx, nil, ErrGuideNotFound
	}
	only := storeOf(stores[i])
	return access.Limit(ctx, *only), only, nil
}

// droppedProduct は、商品の名前を落とした集計を選んだときの断り。商品を 2 つ以上挙げた質問も、これになる。
func droppedProduct(tool string) Reply {
	if tool == ToolStockoutRisk {
		return Reply{Outcome: RefusedOutOfScope, Message: "欠品リスクは、商品の名前では絞れません。店舗は「新宿店で欠品リスクが高い商品は？」のように絞れます。"}
	}
	return Reply{Outcome: RefusedOutOfScope,
		Message: "商品を絞った売上は、1 つの商品の名前で聞いてください。例えば「牛乳の売上は？」のように聞けます。"}
}

// dropsProduct は、質問に商品の名前があるのに、AI が選んだ売上の集計が、その商品で絞られても、商品別に並んでもいないか。
// 全商品の合計が、名指しした商品の売上に見えるのを防ぐ。
func (s *Service) dropsProduct(ctx context.Context, question string, decision Decision) (bool, error) {
	if !slices.Contains([]string{ToolSales, ToolSalesChange, ToolStockoutRisk}, decision.Tool) {
		return false, nil
	}
	var input struct {
		Product string                `json:"product"`
		GroupBy []analytics.Dimension `json:"group_by"`
	}
	// 読めない引数は、実行するときに断る
	if json.Unmarshal(decision.Input, &input) != nil {
		return false, nil
	}
	word := strings.TrimSpace(input.Product)
	if word == "" && slices.Contains(input.GroupBy, analytics.Product) {
		return false, nil
	}
	return s.missesProduct(ctx, question, word)
}

// missesProduct は、質問に、AI が渡した商品の言葉 word に入っていない商品の名前があるか。
func (s *Service) missesProduct(ctx context.Context, question, word string) (bool, error) {
	names, err := s.productsIn(ctx, question)
	// AI が渡した言葉の一部なら、その言葉で絞っている（「りんごジュース」の中の「りんご」）
	return slices.ContainsFunc(names, func(name string) bool { return !strings.Contains(word, name) }), err
}

// productsIn は、text にある商品の名前。
func (s *Service) productsIn(ctx context.Context, text string) ([]string, error) {
	products, err := s.sales.Products(ctx)
	if err != nil {
		return nil, err
	}
	// 長い名前から探し、見つけた所は消す（「低脂肪牛乳」を「牛乳」と数えない）
	slices.SortStableFunc(products, func(a, b analytics.CatalogProduct) int { return cmp.Compare(len(b.Name), len(a.Name)) })
	var names []string
	for _, product := range products {
		if rest, found := cutName(text, product.Name); found {
			text, names = rest, append(names, product.Name)
		}
	}
	return names, nil
}

// namesProductIn は、AI が渡した商品の言葉が、question にあるか。「ヨーグルトで」のように、名前の一部で商品を言い直したときに使う。
func (d Decision) namesProductIn(question string) bool {
	var input struct {
		Product string `json:"product"`
	}
	// 読めない引数は、実行するときに断る
	if json.Unmarshal(d.Input, &input) != nil {
		return false
	}
	word := strings.TrimSpace(input.Product)
	return word != "" && strings.Contains(question, word)
}

// cutName は、text から商品名 name を消した残りと、name があったか。
// カタカナの名前の前後にカタカナが続くところは、別の言葉とみなして残す（「ドーナツグラフ」の「ドーナツ」）。
func cutName(text, name string) (rest string, found bool) {
	first, _ := utf8.DecodeRuneInString(name)
	last, _ := utf8.DecodeLastRuneInString(name)
	parts := strings.Split(text, name)
	rest = parts[0]
	for _, part := range parts[1:] {
		before, _ := utf8.DecodeLastRuneInString(rest)
		after, _ := utf8.DecodeRuneInString(part)
		if katakana(before) && katakana(first) || katakana(last) && katakana(after) {
			rest += name + part
			continue
		}
		rest, found = rest+"\n"+part, true
	}
	return rest, found
}

// 「ー」は、Unicode ではカタカナに入らない
func katakana(r rune) bool { return r == 'ー' || unicode.Is(unicode.Katakana, r) }
