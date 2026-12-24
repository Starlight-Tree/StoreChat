package warehouse_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"storechat/internal/warehouse"
)

// movingSlot は、確定位置を聞かれるたびに、step ずつ進める（写しが読み進める途中）。
type movingSlot struct {
	confirmed warehouse.LSN
	step      warehouse.LSN
	asked     int
	failure   error
}

func (m *movingSlot) End(context.Context) (warehouse.LSN, error) { return 0, nil }

func (m *movingSlot) Confirmed(context.Context) (warehouse.LSN, error) {
	m.asked++
	if m.failure != nil {
		return 0, m.failure
	}
	now := m.confirmed
	m.confirmed += m.step
	return now, nil
}

// Restart は、起点も、確定位置と同じように進める（T-508）。
func (m *movingSlot) Restart(ctx context.Context) (warehouse.LSN, error) { return m.Confirmed(ctx) }

// T-460: 確定位置が決めた位置に届くまで繰り返し、届いたら終わる
func TestWaitForSlotRepeatsUntilTheSlotReachesThePosition(t *testing.T) {
	slot := &movingSlot{confirmed: 100, step: 50}
	if err := warehouse.WaitForSlot(context.Background(), slot, 200, time.Millisecond, time.Minute); err != nil {
		t.Fatal(err)
	}
	if slot.asked != 3 {
		t.Errorf("確定位置を %d 回聞きました（期待は 3 回: 100・150・200）", slot.asked)
	}
}

// T-460: 上限の時間を過ぎたら、両方の位置を挙げて失敗にする。読めないときは、すぐ失敗にする
func TestWaitForSlotGivesUp(t *testing.T) {
	stuck := &movingSlot{confirmed: 0x2BFC041310}
	err := warehouse.WaitForSlot(context.Background(), stuck, 0x2CB5018490, time.Millisecond, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "2B/FC041310") || !strings.Contains(err.Error(), "2C/B5018490") {
		t.Errorf("エラー: %v", err)
	}

	broken := &movingSlot{failure: errors.New("スロットがありません")}
	err = warehouse.WaitForSlot(context.Background(), broken, 1, time.Millisecond, time.Minute)
	if !errors.Is(err, broken.failure) || broken.asked != 1 {
		t.Errorf("エラー: %v（%d 回）", err, broken.asked)
	}
}

// T-508: 起点が決めた位置に届くまで繰り返し、届いたら終わる
func TestWaitForRestartRepeatsUntilTheRestartPointReachesThePosition(t *testing.T) {
	slot := &movingSlot{confirmed: 100, step: 50}
	if err := warehouse.WaitForRestart(context.Background(), slot, 200, time.Millisecond, time.Minute); err != nil {
		t.Fatal(err)
	}
	if slot.asked != 3 {
		t.Errorf("起点を %d 回聞きました（期待は 3 回: 100・150・200）", slot.asked)
	}
}

// T-508: 上限の時間を過ぎたら、両方の位置を挙げて失敗にする。読めないときは、すぐ失敗にする
func TestWaitForRestartGivesUp(t *testing.T) {
	stuck := &movingSlot{confirmed: 0x2BFC042238}
	err := warehouse.WaitForRestart(context.Background(), stuck, 0x2DEB0074B0, time.Millisecond, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "起点") || !strings.Contains(err.Error(), "2B/FC042238") || !strings.Contains(err.Error(), "2D/EB0074B0") {
		t.Errorf("エラー: %v", err)
	}

	broken := &movingSlot{failure: errors.New("スロットがありません")}
	err = warehouse.WaitForRestart(context.Background(), broken, 1, time.Millisecond, time.Minute)
	if !errors.Is(err, broken.failure) || broken.asked != 1 {
		t.Errorf("エラー: %v（%d 回）", err, broken.asked)
	}
}
