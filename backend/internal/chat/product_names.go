package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"storechat/internal/analytics"
)

// 質問の文から商品の名前を見つけ、AI が落としていないかを調べる（docs/adr/0021-named-filter.md・docs/adr/0071-product-sales.md）。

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
