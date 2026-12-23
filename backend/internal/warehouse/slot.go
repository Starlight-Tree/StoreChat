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
}

// WaitForSlot は、スロットの確定位置が at に届くまで、every の間を空けて確かめる。
// 届けば、at より前の WAL を、写しが読み終えている（DB が消せる）。limit を過ぎたら、両方の位置を挙げて失敗にする。
func WaitForSlot(ctx context.Context, slot Slot, at LSN, every, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		confirmed, err := slot.Confirmed(ctx)
		if err != nil {
			return err
		}
		if confirmed >= at {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s の間に、写しが WAL を読み終えませんでした（確定位置 %s、待った位置 %s）", limit, confirmed, at)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
	}
}
