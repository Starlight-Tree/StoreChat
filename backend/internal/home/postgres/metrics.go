// Package postgres は、その人の追っている指標を、アプリの DB に覚える（docs/adr/0068-home-briefing.md）。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/home"
)

// Metrics は、表 home_metrics。
type Metrics struct {
	pool *pgxpool.Pool
}

// NewMetrics は、pool の DB に覚える Metrics を作る。
func NewMetrics(pool *pgxpool.Pool) *Metrics {
	return &Metrics{pool: pool}
}

// MetricsOf は、userID の人の追っている指標を、選んだ順に返す。覚えていなければ、初めの 4 つ。
func (m *Metrics) MetricsOf(ctx context.Context, userID int) ([]string, error) {
	var metrics []string
	err := m.pool.QueryRow(ctx, "SELECT metrics FROM home_metrics WHERE user_id = $1", userID).Scan(&metrics)
	if errors.Is(err, pgx.ErrNoRows) {
		return slices.Clone(home.DefaultMetrics), nil
	}
	if err != nil {
		return nil, fmt.Errorf("追っている指標を読めません: %w", err)
	}
	return metrics, nil
}

// SetMetrics は、userID の人の追っている指標を、metrics の並びで覚え直す。名前と個数は、呼ぶ側が確かめたもの。
func (m *Metrics) SetMetrics(ctx context.Context, userID int, metrics []string) error {
	if _, err := m.pool.Exec(ctx, `INSERT INTO home_metrics (user_id, metrics) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET metrics = excluded.metrics, updated_at = now()`, userID, metrics); err != nil {
		return fmt.Errorf("追っている指標を覚えられません: %w", err)
	}
	return nil
}
