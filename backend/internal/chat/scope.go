package chat

import (
	"context"
	"slices"
	"strings"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 店長の見える範囲（docs/adr/0014-roles.md）と、
// 質問で言われた 1 店舗への絞り込み（docs/adr/0084-verified-questions.md）

// otherStore は、担当でない店舗を聞かれたときの断り。
func otherStore() Reply {
	return Reply{Outcome: RefusedOutOfScope, Message: "見られるのは、担当の店舗のデータだけです。"}
}

// namesOtherStore は、質問に、own でない店舗の名前があるか。「渋谷」のように「店」を省いた言い方と、
// 「横浜港北店」を「横浜」と呼ぶような、店名の頭の 2 文字だけの言い方も数える。
func (s *Service) namesOtherStore(ctx context.Context, question string, own access.Store) (bool, error) {
	stores, err := s.sales.Stores(ctx)
	if err != nil {
		return false, err
	}
	for _, store := range stores {
		if store.ID != own.ID && strings.Contains(question, calledBy(store.Name)) {
			return true, nil
		}
	}
	return false, nil
}

// calledBy は、店舗が呼ばれる最も短い言い方。店名から「店」を除いた、頭の 2 文字（1 文字の店名ならその 1 文字）。
func calledBy(name string) string {
	runes := []rune(strings.TrimSuffix(name, "店"))
	return string(runes[:min(2, len(runes))])
}

func noStore() Reply { return noData("その名前の店舗は見つかりません。") }

// storeOf は、名前で見つけた店舗を、結果を絞った店舗にする。
func storeOf(found analytics.Entity) *access.Store {
	return &access.Store{ID: found.ID, Name: found.Name}
}

// narrow は、道具の store で言われた 1 店舗だけを見る context と、その店舗を返す（docs/adr/0084-verified-questions.md）。
// 絞り方は、店長の画面と同じ（docs/adr/0014-roles.md）。言われていなければ、ctx のままで、店舗は nil。
// 1 つに決まらないか、店長がほかの店舗を求めたら、返す断りを refusal に入れる。
func (s *Service) narrow(ctx context.Context, name string) (narrowed context.Context, only *access.Store, refusal *Reply, err error) {
	only, refusal, err = s.namedStore(ctx, name)
	if err != nil || refusal != nil || only == nil {
		return ctx, nil, refusal, err
	}
	if own, limited := access.Limited(ctx); limited && own.ID != only.ID {
		reply := otherStore()
		return ctx, nil, &reply, nil
	}
	return access.Limit(ctx, *only), only, nil, nil
}

// namedStore は、道具の store で言われた 1 店舗。言われていなければ nil で、1 つに決まらなければ、返す断りを refusal に入れる。
// 店長の担当かは見ない（集計と予測を読むときに access.ErrForbidden になる）。
func (s *Service) namedStore(ctx context.Context, name string) (only *access.Store, refusal *Reply, err error) {
	if strings.TrimSpace(name) == "" {
		return nil, nil, nil
	}
	stores, err := s.findStores(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	if len(stores) != 1 {
		reply := noStore()
		return nil, &reply, nil
	}
	return storeOf(stores[0]), nil, nil
}

// findStores は、名前に当てはまる店舗を返す。名前がちょうど合うものがあれば、それだけにする。
func (s *Service) findStores(ctx context.Context, name string) ([]analytics.Entity, error) {
	matches, err := s.sales.Find(ctx, name)
	if err != nil {
		return nil, err
	}
	var found []analytics.Entity
	for _, match := range matches {
		if match.Kind != analytics.StoreEntity {
			continue
		}
		if match.Name == strings.TrimSpace(name) {
			return []analytics.Entity{match}, nil
		}
		found = append(found, match)
	}
	return found, nil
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
