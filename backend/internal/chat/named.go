package chat

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 名指しした店舗・地域・カテゴリで絞れない集計は、答えずに断る（docs/adr/0021-named-filter.md）。
// 集計の道具が絞れるのは、店舗 1 つだけ（docs/adr/0084-verified-questions.md）。AI が名指しを落とすと、全店舗の数字が、名指しした相手の数字に見えてしまう

// unfilteredName は、名指しした相手で絞れない集計を選んだときの断り。
func unfilteredName() Reply {
	return Reply{Outcome: RefusedOutOfScope,
		Message: "この聞き方では、名前を挙げた店舗・地域・カテゴリだけの数字を出せません。「先月の店舗別の売上」のように、並べて見る聞き方なら答えられます。"}
}

// 相手を広げる言い方。前の質問の、同じ組の名指しを取り消す
var (
	allPlaces = regexp.MustCompile(`(全|全ての|すべての|全部の)(店|地域)|全国`)
	allGoods  = regexp.MustCompile(`(全|全ての|すべての|全部の)(商品|カテゴリ)`)
)

// isPlace は、場所（店舗・地域）か。違えば、品物（カテゴリ・商品）。言い直したかどうかは、この 2 組で見る。
func isPlace(kind analytics.EntityKind) bool {
	return kind == analytics.StoreEntity || kind == analytics.RegionEntity
}

// targets は、text が名指しした店舗・地域・カテゴリ・商品。
func (s *Service) targets(ctx context.Context, text string) ([]analytics.Entity, error) {
	entities, err := s.sales.Named(ctx)
	if err != nil {
		return nil, err
	}
	products, err := s.productsIn(ctx, text)
	if err != nil {
		return nil, err
	}
	found := slices.DeleteFunc(slices.Clone(entities), func(e analytics.Entity) bool { return !strings.Contains(text, called(e)) })
	for _, name := range products {
		found = append(found, analytics.Entity{Kind: analytics.ProductEntity, Name: name})
	}
	return found, nil
}

// readTargets は、直前の質問が名指しした相手を読む。聞き返しへの答えは、いつも続きなので、AI には聞かない。
func (s *Service) readTargets(ctx context.Context, previous *Previous) (err error) {
	if previous == nil {
		return nil
	}
	if previous.targets, err = s.targets(ctx, previous.earlier+"\n"+previous.Question); err != nil || previous.clarified {
		return err
	}
	for _, target := range previous.targets {
		previous.Named = append(previous.Named, target.Name)
	}
	return nil
}

// kept は、前の質問から引き継ぐ名指し。聞き返しへの答えか、AI が続きとみなした質問のときだけ
// （「渋谷店の先月の売上は？」のあとの「カテゴリ別で」の「渋谷店」を忘れない）。
// 今の質問で、場所か品物を言い直すか広げていれば、その組だけは引き継がない。
func (s *Service) kept(ctx context.Context, question string, previous *Previous, decision Decision) ([]string, error) {
	if previous == nil || len(previous.targets) == 0 || !previous.clarified && !decision.sameTarget {
		return nil, nil
	}
	now, err := s.targets(ctx, question)
	if err != nil {
		return nil, err
	}
	place := allPlaces.MatchString(question)
	goods := allGoods.MatchString(question) || decision.namesProductIn(question)
	for _, target := range now {
		if isPlace(target.Kind) {
			place = true
		} else {
			goods = true
		}
	}
	var names []string
	for _, target := range previous.targets {
		if isPlace(target.Kind) && !place || !isPlace(target.Kind) && !goods {
			names = append(names, target.Name)
		}
	}
	return names, nil
}

// called は、店舗・地域・カテゴリの、名指しとみなす言い方。
func called(entity analytics.Entity) string {
	if entity.Kind == analytics.StoreEntity {
		return calledBy(entity.Name)
	}
	return entity.Name
}

// coverage は、AI が選んだ集計が、名指しを満たせるか。店舗・地域・カテゴリの行が並ぶか、その店舗だけの答えか。
type coverage struct {
	stores, regions, categories bool
	onlyStore                   string // 道具の store で絞った店舗
}

// covers は、AI の選択が満たせる名指し。集計でない道具（聞き返し・断り・説明）と、読めない引数は ok が false。
func covers(decision Decision) (cover coverage, ok bool) {
	var input struct {
		GroupBy []analytics.Dimension `json:"group_by"`
		Report  string                `json:"report"`
		Store   string                `json:"store"`
	}
	// 読めない引数は、実行するときに断る
	if len(decision.Input) > 0 && json.Unmarshal(decision.Input, &input) != nil {
		return coverage{}, false
	}
	// 1 店舗に絞ったら、店舗ごとの表でも、ほかの店舗の行は並ばない
	allStores := strings.TrimSpace(input.Store) == ""
	switch decision.Tool {
	case ToolSales:
		return coverage{stores: allStores && slices.Contains(input.GroupBy, analytics.Store), onlyStore: input.Store,
			regions: slices.Contains(input.GroupBy, analytics.Region), categories: slices.Contains(input.GroupBy, analytics.Category)}, true
	case ToolInventory:
		// 在庫の回転率は店舗ごとの表。欠品は商品の表
		return coverage{stores: allStores && input.Report == ReportTurnover, onlyStore: input.Store}, true
	case ToolCustomers:
		// 客単価は店舗ごとの表。リピート率は地域ごとの表で、店舗では絞れない
		if input.Report == ReportRepeat {
			return coverage{regions: true}, true
		}
		return coverage{stores: allStores && input.Report == ReportSpend, onlyStore: input.Store}, true
	case ToolForecast:
		return coverage{onlyStore: input.Store}, true
	case ToolSalesChange:
		// 店舗の内訳は、差の大きい順に 3 つだけなので、店舗の名指しは、その店舗に絞ったときだけ満たす
		return coverage{onlyStore: input.Store}, true
	case ToolStockoutRisk:
		// 商品は上から 5 件だけなので、店舗の名指しは、その店舗に絞ったときだけ満たす
		return coverage{onlyStore: input.Store}, true
	case ToolEvents:
		// 店舗ごとの行が並ぶ
		return coverage{stores: true}, true
	case ToolRanking:
		return coverage{onlyStore: input.Store}, true
	case ToolAccuracy:
		return coverage{}, true
	}
	return coverage{}, false
}

// unfiltered は、質問が名指しした店舗・地域・カテゴリを、AI が選んだ集計で絞れないか。
// 店長の担当の店舗は、どの集計も担当の店舗だけなので、満たしているとみなす。
func (s *Service) unfiltered(ctx context.Context, question string, decision Decision) (bool, error) {
	cover, ok := covers(decision)
	if !ok {
		return false, nil
	}
	named, err := s.sales.Named(ctx)
	if err != nil {
		return false, err
	}
	own, limited := access.Limited(ctx)
	for _, entity := range named {
		switch entity.Kind {
		case analytics.StoreEntity:
			name := calledBy(entity.Name)
			if (limited && entity.ID == own.ID) || !strings.Contains(question, name) {
				continue
			}
			if !cover.stores && !strings.Contains(cover.onlyStore, name) {
				return true, nil
			}
		case analytics.RegionEntity:
			if strings.Contains(question, entity.Name) && !cover.regions {
				return true, nil
			}
		case analytics.CategoryEntity:
			if strings.Contains(question, entity.Name) && !cover.categories {
				return true, nil
			}
		}
	}
	return false, nil
}
