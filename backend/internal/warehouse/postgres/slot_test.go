package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse/postgres"
)

// T-462: いまの WAL の末尾を返す。スロットが無いか、確定位置が無い（論理スロットでない）ときは、スロットの名前つきで失敗にする
func TestSlotReadsTheWALEndAndTheConfirmedPosition(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)

	end, err := postgres.NewSlot(pool, "storechat_missing").End(ctx)
	if err != nil || end == 0 {
		t.Fatalf("末尾: %v %v", end, err)
	}

	if _, err := postgres.NewSlot(pool, "storechat_missing").Confirmed(ctx); err == nil || !strings.Contains(err.Error(), "storechat_missing") {
		t.Errorf("無いスロット: %v", err)
	}

	// 手元と CI の DB は論理の変更の記録を書かないので、確定位置の無い物理スロットで、確定位置が無いときを確かめる。
	// 論理スロットの確定位置を読むのは、本番のバッチで確かめる。スロットは DB の外（クラスタ全体）にあるので、名前を分けて消す
	name := fmt.Sprintf("storechat_test_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "SELECT pg_create_physical_replication_slot($1)", name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "SELECT pg_drop_replication_slot($1)", name); err != nil {
			t.Error(err)
		}
	})
	if _, err := postgres.NewSlot(pool, name).Confirmed(ctx); err == nil || !strings.Contains(err.Error(), name) {
		t.Errorf("物理スロット: %v", err)
	}
}

// T-510: スロットの起点を返す。スロットが無いか、起点が無い（WAL を確保していない）ときは、スロットの名前つきで失敗にする
func TestSlotReadsTheRestartPoint(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)

	if _, err := postgres.NewSlot(pool, "storechat_missing").Restart(ctx); err == nil || !strings.Contains(err.Error(), "storechat_missing") {
		t.Errorf("無いスロット: %v", err)
	}

	// 手元と CI の DB は論理の変更の記録を書かないので、物理スロットで確かめる。作るときに WAL を確保すると、起点が付く
	for _, c := range []struct {
		name    string
		reserve bool
	}{{"確保しない", false}, {"確保する", true}} {
		t.Run(c.name, func(t *testing.T) {
			name := fmt.Sprintf("storechat_test_%d", time.Now().UnixNano())
			if _, err := pool.Exec(ctx, "SELECT pg_create_physical_replication_slot($1, $2)", name, c.reserve); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := pool.Exec(context.Background(), "SELECT pg_drop_replication_slot($1)", name); err != nil {
					t.Error(err)
				}
			})
			slot := postgres.NewSlot(pool, name)
			restart, err := slot.Restart(ctx)
			if !c.reserve {
				if err == nil || !strings.Contains(err.Error(), name) {
					t.Errorf("起点の無いスロット: %v %v", restart, err)
				}
				return
			}
			end, endErr := slot.End(ctx)
			if err != nil || endErr != nil || restart == 0 || restart > end {
				t.Errorf("起点 %v（%v）、末尾 %v（%v）", restart, err, end, endErr)
			}
		})
	}
}
