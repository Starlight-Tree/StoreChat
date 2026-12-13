package chat

import (
	"context"
	"strings"

	"storechat/internal/domain/access"
)

// 店長の見える範囲（docs/adr/0014-roles.md）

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
