package chat

import (
	"context"
	"strings"

	"storechat/internal/access"
)

// 店長の見える範囲（docs/adr/0014-roles.md）

// otherStore は、担当でない店舗を聞かれたときの断り。
func otherStore() Reply {
	return Reply{Outcome: RefusedOutOfScope, Message: "見られるのは、担当の店舗のデータだけです。"}
}

// namesOtherStore は、質問に、own でない店舗の名前があるか。「渋谷」のように「店」を省いた言い方も数える。
func (s *Service) namesOtherStore(ctx context.Context, question string, own access.Store) (bool, error) {
	stores, err := s.sales.Stores(ctx)
	if err != nil {
		return false, err
	}
	for _, store := range stores {
		if store.ID != own.ID && strings.Contains(question, strings.TrimSuffix(store.Name, "店")) {
			return true, nil
		}
	}
	return false, nil
}
