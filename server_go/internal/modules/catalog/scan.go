package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"terax_server/internal/core/contract"
)

const catalogSnapshotBatchSize = 1000

var _ contract.CatalogSnapshotQueryPort = (*Service)(nil)

// ScanEffective 在同一个 MySQL REPEATABLE READ 只读事务中扫描基础型号和变体。
// 主键游标不依赖评分或页码，候选筛选、参数继承、跑分装载始终共享同一快照。
func (s *Service) ScanEffective(ctx context.Context, filter contract.CatalogFilter, visit func([]contract.EffectiveHardwareItem) error) (int64, error) {
	if visit == nil {
		return 0, fmt.Errorf("catalog snapshot requires a visitor")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	tx := s.db.WithContext(ctx).Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if tx.Error != nil {
		return 0, fmt.Errorf("begin catalog snapshot: %w", tx.Error)
	}
	defer tx.Rollback()
	snapshot := *s
	snapshot.db = tx
	rf, err := snapshot.resolveFilter(ctx, filter)
	if err != nil {
		return 0, err
	}
	var total int64
	if !rf.emptyArchMatch {
		if rf.includeBase {
			n, err := snapshot.scanEffectiveKind(ctx, rf, false, visit)
			if err != nil {
				return 0, err
			}
			total += n
		}
		if rf.includeVariant {
			n, err := snapshot.scanEffectiveKind(ctx, rf, true, visit)
			if err != nil {
				return 0, err
			}
			total += n
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit().Error; err != nil {
		return 0, fmt.Errorf("commit catalog snapshot: %w", err)
	}
	return total, nil
}

func (s *Service) scanEffectiveKind(ctx context.Context, rf resolvedFilter, variant bool, visit func([]contract.EffectiveHardwareItem) error) (int64, error) {
	var cursor uint64
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		var candidates []listCandidate
		if variant {
			query := s.applyVariantFilters(
				s.db.WithContext(ctx).Table("terax_variant v").
					Select("p.`id` AS `product_id`, v.`id` AS `variant_id`").
					Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"), rf,
			)
			if err := query.Where("v.`id` > ?", cursor).Order("v.`id` ASC").Limit(catalogSnapshotBatchSize).Scan(&candidates).Error; err != nil {
				return 0, err
			}
		} else {
			query := s.applyBaseFilters(s.db.WithContext(ctx).Table("terax_product").Select("`id` AS `product_id`"), rf)
			if err := query.Where("`id` > ?", cursor).Order("`id` ASC").Limit(catalogSnapshotBatchSize).Scan(&candidates).Error; err != nil {
				return 0, err
			}
		}
		if len(candidates) == 0 {
			return total, nil
		}
		last := candidates[len(candidates)-1]
		next := last.ProductID
		if variant {
			next = last.VariantID
		}
		if next <= cursor {
			return 0, fmt.Errorf("catalog snapshot cursor did not advance")
		}
		items, err := s.hydrateCandidates(ctx, candidates)
		if err != nil {
			return 0, err
		}
		if len(items) != len(candidates) {
			return 0, fmt.Errorf("catalog snapshot could not hydrate all candidates")
		}
		if err := visit(items); err != nil {
			return 0, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		total += int64(len(items))
		cursor = next
		if len(candidates) < catalogSnapshotBatchSize {
			return total, nil
		}
	}
}
