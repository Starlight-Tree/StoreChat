package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/domain/access"
)

// CatalogCategory は、商品のカテゴリ。
type CatalogCategory struct {
	ID   int
	Name string
}

// CatalogProduct は、選べる商品。
type CatalogProduct struct {
	ID         int
	Name       string
	CategoryID int
}

// Catalog は、ガイドで選べるもの（docs/adr/0019-guide-mode.md）。
type Catalog struct {
	From, To   time.Time // データがある期間
	Stores     []Entity
	Categories []CatalogCategory
	Products   []CatalogProduct
}

// Catalog は、選べるものを返す。店長には、担当の店舗だけを返す。
func (s *Sales) Catalog(ctx context.Context) (Catalog, error) {
	var catalog Catalog
	var err error
	if catalog.From, catalog.To, err = s.DataPeriod(ctx); err != nil {
		return Catalog{}, err
	}
	stores, err := s.Stores(ctx)
	if err != nil {
		return Catalog{}, err
	}
	for _, store := range stores {
		if id := access.StoreID(ctx); id == nil || *id == store.ID {
			catalog.Stores = append(catalog.Stores, store)
		}
	}
	rows, err := s.pool.Query(ctx, "SELECT category_id::int, category_name FROM categories ORDER BY category_id")
	if err != nil {
		return Catalog{}, fmt.Errorf("カテゴリを読めません: %w", err)
	}
	if catalog.Categories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CatalogCategory]); err != nil {
		return Catalog{}, fmt.Errorf("カテゴリを読めません: %w", err)
	}
	rows, err = s.pool.Query(ctx, "SELECT product_id::int, product_name, category_id::int FROM products ORDER BY product_id")
	if err != nil {
		return Catalog{}, fmt.Errorf("商品を読めません: %w", err)
	}
	if catalog.Products, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CatalogProduct]); err != nil {
		return Catalog{}, fmt.Errorf("商品を読めません: %w", err)
	}
	return catalog, nil
}
