package warehouse

// 写しが、元の DB の変更の記録（WAL）をどこまで読んだか（docs/adr/0047-source-databases-cdc.md）。
// WAL は、同じインスタンスのほかの DB の書き込みも入る 1 本の記録。読んだ印（スロット）が進まないと、DB は印より後ろを消せない。

import (
	"context"
	"fmt"
	"time"
)

// LSN は、WAL の中の位置（先頭からのバイト数）。
type LSN uint64

// String は、PostgreSQL と同じ「2B/FC041310」の形（上位 32 ビット/下位 32 ビットの 16 進）。
func (l LSN) String() string { return fmt.Sprintf("%X/%X", uint64(l)>>32, uint32(l)) }

// Slot は、元の DB の、写しが読んだ印（複製スロット）。
type Slot interface {
	// End は、いまの WAL の末尾の位置を返す。
	End(ctx context.Context) (LSN, error)
	// Confirmed は、写しが「ここまで受け取った」と DB に伝えた位置（確定位置）を返す。
	Confirmed(ctx context.Context) (LSN, error)
	// Restart は、スロットの起点（DB が WAL を消せる境目。これより後ろは残す）を返す。
	// 起点は、確定位置より 1 回遅れて進む（PostgreSQL は、次の確定の連絡で、前に決めた起点を当てはめる）。
	Restart(ctx context.Context) (LSN, error)
}

// NotReachedError は、位置が上限の時間までに届かなかったこと（読めなかったときとは分ける）。
type NotReachedError struct{ message string }

func (e *NotReachedError) Error() string { return e.message }

// WaitForSlot は、スロットの確定位置が at に届くまで、every の間を空けて確かめる。
// 届けば、at より前の WAL を、写しが読み終えている。limit を過ぎたら、両方の位置を挙げた NotReachedError で失敗にする。
func WaitForSlot(ctx context.Context, slot Slot, at LSN, every, limit time.Duration) error {
	return waitForPosition(ctx, slot.Confirmed, at, every, limit, func(confirmed LSN) string {
		return fmt.Sprintf("%s の間に、写しが WAL を読み終えませんでした（確定位置 %s、待った位置 %s）", limit, confirmed, at)
	})
}

// WaitForRestart は、スロットの起点が at に届くまで、every の間を空けて確かめる。
// 届けば、DB は at より前の WAL を消せる（止めている間に、読み終えた WAL を残さない）。limit を過ぎたら、両方の位置を挙げた NotReachedError で失敗にする。
func WaitForRestart(ctx context.Context, slot Slot, at LSN, every, limit time.Duration) error {
	return waitForPosition(ctx, slot.Restart, at, every, limit, func(restart LSN) string {
		return fmt.Sprintf("%s の間に、スロットの起点が届きませんでした（起点 %s、待った位置 %s）", limit, restart, at)
	})
}

// waitForPosition は、read の位置が at に届くまで、every の間を空けて読む。
// limit を過ぎたら、最後に読んだ位置で giveUp が作る文の NotReachedError を返す。読めないときは、その失敗をそのまま返す。
func waitForPosition(ctx context.Context, read func(context.Context) (LSN, error), at LSN, every, limit time.Duration, giveUp func(LSN) string) error {
	deadline := time.Now().Add(limit)
	for {
		position, err := read(ctx)
		if err != nil {
			return err
		}
		if position >= at {
			return nil
		}
		if time.Now().After(deadline) {
			return &NotReachedError{message: giveUp(position)}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
	}
}
