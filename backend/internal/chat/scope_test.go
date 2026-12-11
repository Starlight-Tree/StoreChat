package chat_test

import (
	"context"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// T-108。データは e2e/fixture.sql（店舗は、新宿店と渋谷店）
func TestManagerAskingAboutAnotherStoreIsRefused(t *testing.T) {
	sales := analytics.NewSales(dbtest.WithFixture(t))
	headquarters := context.Background()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})

	for _, c := range []struct {
		who      string
		ctx      context.Context
		question string
		refused  bool
	}{
		{"店長", manager, "渋谷店の客単価は？", true},
		{"店長", manager, "渋谷の客単価は？", true},
		{"店長", manager, "新宿店と渋谷店の客単価を比べて", true},
		{"店長", manager, "新宿店の客単価は？", false},
		{"店長", manager, "客単価は？", false},
		{"本部", headquarters, "渋谷店の客単価は？", false},
	} {
		ai := &fakeAI{decision: choose("get_customers", `{"report":"spend"}`)}
		reply, err := chat.NewService(chat.Options{AI: ai, Sales: sales}).Answer(c.ctx, 1, c.question)
		if err != nil {
			t.Fatal(err)
		}
		if !c.refused {
			if reply.Outcome != chat.Answered {
				t.Errorf("%s「%s」は答えるはず: %s %q", c.who, c.question, reply.Outcome, reply.Message)
			}
			continue
		}
		if reply.Outcome != chat.RefusedOutOfScope || reply.Message != "見られるのは、担当の店舗のデータだけです。" || reply.Report != nil {
			t.Errorf("%s「%s」は断るはず: %s %q", c.who, c.question, reply.Outcome, reply.Message)
		}
		if ai.calls != 0 {
			t.Errorf("%s「%s」で、AI を呼んでいます", c.who, c.question)
		}
	}
}
