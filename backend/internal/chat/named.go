package chat

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 名指しした店舗・地域・カテゴリで絞れない集計は、答えずに断る（docs/adr/0021-named-filter.md）。
// 集計の道具には、店舗などで絞る引数がない。AI が名指しを落とすと、全店舗の数字が、名指しした相手の数字に見えてしまう

// unfilteredName は、名指しした相手で絞れない集計を選んだときの断り。
func unfilteredName() Reply {
	return Reply{Outcome: RefusedOutOfScope,
		Message: "店舗・地域・カテゴリを 1 つに絞った集計は、まだできません。「先月の店舗別の売上」のように、並べて見る聞き方なら答えられます。"}
}

// allStores は、どの店舗も指さない言い方（「全店舗」「全店」）。前の質問の店舗を取り消す。
const allStores = "全店"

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
// 同じ種類の相手を今の質問で言い直していれば、引き継がない。
func (s *Service) kept(ctx context.Context, question string, previous *Previous, decision Decision) ([]string, error) {
	if previous == nil || len(previous.targets) == 0 || !previous.clarified && !decision.sameTarget {
		return nil, nil
	}
	now, err := s.targets(ctx, question)
	if err != nil {
		return nil, err
	}
	restated := map[analytics.EntityKind]bool{analytics.StoreEntity: strings.Contains(question, allStores),
		analytics.ProductEntity: decision.namesProductIn(question)}
	for _, target := range now {
		restated[target.Kind] = true
	}
	var names []string
	for _, target := range previous.targets {
		if !restated[target.Kind] {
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

// coverage は、AI が選んだ集計が、名指しを満たせるか。店舗・地域・カテゴリの行が並ぶか、その店舗の予測か。
type coverage struct {
	stores, regions, categories bool
	forecastStore               string // 予測で指定した店舗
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
	switch decision.Tool {
	case ToolSales:
		return coverage{stores: slices.Contains(input.GroupBy, analytics.Store),
			regions: slices.Contains(input.GroupBy, analytics.Region), categories: slices.Contains(input.GroupBy, analytics.Category)}, true
	case ToolInventory:
		// 在庫の回転率は店舗ごとの表。欠品は商品の表で、店舗で絞れない
		return coverage{stores: input.Report == ReportTurnover}, true
	case ToolCustomers:
		// 客単価は店舗ごと、リピート率は地域ごとの表
		return coverage{stores: input.Report == ReportSpend, regions: input.Report == ReportRepeat}, true
	case ToolForecast:
		return coverage{forecastStore: input.Store}, true
	case ToolRanking, ToolAccuracy:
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
			if !cover.stores && !strings.Contains(cover.forecastStore, name) {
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
