package chat_test

import (
	"context"
	"testing"

	"storechat/internal/access"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// T-108。データは e2e/fixture.sql（店舗は、新宿店と渋谷店）
func TestManagerAskingAboutAnotherStoreIsRefused(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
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

// T-143（#42）。fixture の店舗（新宿店・渋谷店）に、店名が長い店舗を足す。
// 店名の頭の部分（「横浜」「名古屋」）だけでも、ほかの店舗として断る。1 文字だけの一致では断らない
func TestManagerAskingAboutAnotherStoreByItsPlaceName(t *testing.T) {
	pool := dbtest.WithFixture(t)
	headquarters := context.Background()
	if _, err := pool.Exec(headquarters, `INSERT INTO stores (store_id, store_name, region_id, location_type)
		VALUES (3, '横浜港北店', 1, 'suburb'), (4, '名古屋栄店', 1, 'station')`); err != nil {
		t.Fatal(err)
	}
	sales := analyticspg.NewSales(pool)
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})

	for _, c := range []struct {
		ctx      context.Context
		question string
		refused  bool
	}{
		{manager, "横浜の客単価は？", true},
		{manager, "横浜港の客単価は？", true},
		{manager, "横浜港北の客単価は？", true},
		{manager, "名古屋の客単価は？", true},
		{manager, "新宿と名古屋を比べて", true},
		{manager, "新宿の客単価は？", false},
		{manager, "客単価は？", false},
		{manager, "横断的に見て、客単価は？", false},
		{manager, "名前の長い商品の客単価は？", false},
		{headquarters, "横浜の客単価は？", false},
	} {
		ai := &fakeAI{decision: choose("get_customers", `{"report":"spend"}`)}
		reply, err := chat.NewService(chat.Options{AI: ai, Sales: sales}).Answer(c.ctx, 1, c.question)
		if err != nil {
			t.Fatal(err)
		}
		if !c.refused {
			if reply.Outcome != chat.Answered {
				t.Errorf("「%s」は答えるはず: %s %q", c.question, reply.Outcome, reply.Message)
			}
			continue
		}
		if reply.Outcome != chat.RefusedOutOfScope || reply.Message != "見られるのは、担当の店舗のデータだけです。" || reply.Report != nil {
			t.Errorf("「%s」は断るはず: %s %q", c.question, reply.Outcome, reply.Message)
		}
		if ai.calls != 0 {
			t.Errorf("「%s」で、AI を呼んでいます", c.question)
		}
	}
}
