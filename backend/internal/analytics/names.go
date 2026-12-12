package analytics

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// EntityKind は、名前が指すものの種類。
type EntityKind string

const (
	ProductEntity  EntityKind = "product"
	RegionEntity   EntityKind = "region"
	StoreEntity    EntityKind = "store"
	CategoryEntity EntityKind = "category"
)

// Entity は、名前に当てはまった店舗・地域・商品。
type Entity struct {
	Kind EntityKind
	ID   int
	Name string
}

// Find は、名前に name を含む店舗・地域・商品を返す。name が空なら、何も返さない。
func (s *Sales) Find(ctx context.Context, name string) ([]Entity, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	// strpos は、% や _ もただの文字として探す
	rows, err := s.pool.Query(ctx, `
		SELECT 'product' AS kind, product_id::int AS id, product_name AS name FROM products WHERE strpos(product_name, $1) > 0
		UNION ALL
		SELECT 'region', region_id::int, region_name FROM regions WHERE strpos(region_name, $1) > 0
		UNION ALL
		SELECT 'store', store_id::int, store_name FROM stores WHERE strpos(store_name, $1) > 0
		ORDER BY kind, id`, name)
	if err != nil {
		return nil, fmt.Errorf("名前を探せません: %w", err)
	}
	defer rows.Close()
	var found []Entity
	for rows.Next() {
		var entity Entity
		if err := rows.Scan(&entity.Kind, &entity.ID, &entity.Name); err != nil {
			return nil, fmt.Errorf("名前を読めません: %w", err)
		}
		found = append(found, entity)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("名前を探せません: %w", err)
	}
	return found, nil
}

// Named は、質問で名指しできる店舗・地域・カテゴリを、全部返す（docs/adr/0021-named-filter.md）。
func (s *Sales) Named(ctx context.Context) ([]Entity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT 'store' AS kind, store_id::int AS id, store_name AS name FROM stores
		UNION ALL
		SELECT 'region', region_id::int, region_name FROM regions
		UNION ALL
		SELECT 'category', category_id::int, category_name FROM categories
		ORDER BY kind, id`)
	if err != nil {
		return nil, fmt.Errorf("名前を読めません: %w", err)
	}
	named, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Entity])
	if err != nil {
		return nil, fmt.Errorf("名前を読めません: %w", err)
	}
	return named, nil
}

// Stores は、全部の店舗を返す。
func (s *Sales) Stores(ctx context.Context) ([]Entity, error) {
	rows, err := s.pool.Query(ctx, "SELECT 'store' AS kind, store_id::int, store_name FROM stores ORDER BY store_id")
	if err != nil {
		return nil, fmt.Errorf("店舗を読めません: %w", err)
	}
	stores, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Entity])
	if err != nil {
		return nil, fmt.Errorf("店舗を読めません: %w", err)
	}
	return stores, nil
}
