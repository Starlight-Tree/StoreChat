package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// Slot は、元の DB の複製スロットの、確定位置と、起点と、WAL の末尾を読む。位置は '0/0' からのバイト数で受け取る。
type Slot struct {
	pool *pgxpool.Pool
	name string
}

// NewSlot は、pool の DB の、name のスロットを読む。
func NewSlot(pool *pgxpool.Pool, name string) *Slot { return &Slot{pool: pool, name: name} }

var _ warehouse.Slot = (*Slot)(nil)

// End は、いまの WAL の末尾の位置を返す。
func (s *Slot) End(ctx context.Context) (warehouse.LSN, error) {
	var end int64
	if err := s.pool.QueryRow(ctx, "SELECT (pg_current_wal_lsn() - '0/0'::pg_lsn)::bigint").Scan(&end); err != nil {
		return 0, fmt.Errorf("WAL の末尾を読めません: %w", err)
	}
	return warehouse.LSN(end), nil
}

// Confirmed は、スロットの確定位置を返す。スロットが無いか、確定位置が無い（論理スロットでない）ときは失敗にする。
func (s *Slot) Confirmed(ctx context.Context) (warehouse.LSN, error) {
	var confirmed *int64
	err := s.pool.QueryRow(ctx,
		"SELECT (confirmed_flush_lsn - '0/0'::pg_lsn)::bigint FROM pg_replication_slots WHERE slot_name = $1", s.name).Scan(&confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("スロット %s がありません", s.name)
	}
	if err != nil {
		return 0, fmt.Errorf("スロット %s の確定位置を読めません: %w", s.name, err)
	}
	if confirmed == nil {
		return 0, fmt.Errorf("スロット %s に確定位置がありません（論理スロットでない）", s.name)
	}
	return warehouse.LSN(*confirmed), nil
}

// Restart は、スロットの起点（DB が WAL を消せる境目）を返す。スロットが無いか、起点が無い（WAL を確保していない）ときは失敗にする。
func (s *Slot) Restart(ctx context.Context) (warehouse.LSN, error) {
	var restart *int64
	err := s.pool.QueryRow(ctx,
		"SELECT (restart_lsn - '0/0'::pg_lsn)::bigint FROM pg_replication_slots WHERE slot_name = $1", s.name).Scan(&restart)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("スロット %s がありません", s.name)
	}
	if err != nil {
		return 0, fmt.Errorf("スロット %s の起点を読めません: %w", s.name, err)
	}
	if restart == nil {
		return 0, fmt.Errorf("スロット %s に起点がありません（WAL を確保していない）", s.name)
	}
	return warehouse.LSN(*restart), nil
}
