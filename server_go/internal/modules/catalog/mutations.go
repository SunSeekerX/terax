package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
)

var errVariantParentChanged = errors.New("variant parent changed during deletion; retry")

func (s *Service) DeleteProduct(ctx context.Context, id uint64) error {
	var event contract.HardwareCatalogUpdatedEvent
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row ProductModel
		if err := tx.Select("id", "slug", "category").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		var variants []string
		if err := tx.Model(&VariantModel{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("`product_id` = ?", id).Order("`id`").Pluck("slug", &variants).Error; err != nil {
			return err
		}
		if err := tx.Delete(&ProductModel{}, id).Error; err != nil {
			return err
		}
		event = contract.HardwareCatalogUpdatedEvent{
			Reason: "admin_delete_product", Category: row.Category,
			Slugs: append([]string{row.Slug}, variants...), UpdatedAt: time.Now().UTC(),
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err == nil && event.Reason != "" && s.events != nil {
		host.Publish(ctx, s.events, event)
	}
	return err
}

func (s *Service) DeleteVariant(ctx context.Context, id uint64) error {
	for attempt := 0; attempt < 3; attempt++ {
		var candidate VariantModel
		if err := s.db.WithContext(ctx).Select("product_id").Take(&candidate, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		event, err := s.deleteVariantWithParent(ctx, id, candidate.ProductID)
		if errors.Is(err, errVariantParentChanged) {
			continue
		}
		if err == nil && event.Reason != "" && s.events != nil {
			host.Publish(ctx, s.events, event)
		}
		return err
	}
	return errVariantParentChanged
}

func (s *Service) deleteVariantWithParent(ctx context.Context, id, parentID uint64) (contract.HardwareCatalogUpdatedEvent, error) {
	var event contract.HardwareCatalogUpdatedEvent
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 与删除父产品保持父→子锁顺序。重读父关联，避免预读后改挂造成错误事件。
		var product ProductModel
		if err := tx.Select("category").Clauses(clause.Locking{Strength: "SHARE"}).Take(&product, parentID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var row VariantModel
		if err := tx.Select("id", "slug", "product_id").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if row.ProductID != parentID {
			return errVariantParentChanged
		}
		if err := tx.Delete(&VariantModel{}, id).Error; err != nil {
			return err
		}
		event = contract.HardwareCatalogUpdatedEvent{
			Reason: "admin_delete_variant", Category: product.Category,
			Slugs: []string{row.Slug}, UpdatedAt: time.Now().UTC(),
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	return event, err
}
