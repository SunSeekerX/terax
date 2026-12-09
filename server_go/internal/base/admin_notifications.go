package base

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

type AdminNotification struct {
	ID          uint64         `gorm:"column:id;primaryKey;autoIncrement;index:idx_notification_state_id,priority:2" json:"id,string"`
	Source      string         `gorm:"column:source;type:varchar(64) CHARACTER SET ascii COLLATE ascii_bin;not null;uniqueIndex:uk_notification_source_key" json:"source"`
	SourceLabel string         `gorm:"column:source_label;size:64;not null" json:"sourceLabel"`
	DedupKey    string         `gorm:"column:dedup_key;type:varchar(160) CHARACTER SET ascii COLLATE ascii_bin;not null;uniqueIndex:uk_notification_source_key" json:"-"`
	Kind        string         `gorm:"column:kind;size:16;not null" json:"kind"`
	Level       string         `gorm:"column:level;size:16;not null" json:"level"`
	Title       string         `gorm:"column:title;size:200;not null" json:"title"`
	Content     string         `gorm:"column:content;type:text;not null" json:"content"`
	ActionPath  string         `gorm:"column:action_path;size:512;not null;default:''" json:"actionPath"`
	ActionLabel string         `gorm:"column:action_label;size:80;not null;default:''" json:"actionLabel"`
	State       string         `gorm:"column:state;size:16;not null;default:open;index:idx_notification_state_id;index:idx_notification_cleanup,priority:1" json:"state"`
	Occurrences uint64         `gorm:"column:occurrences;not null;default:1" json:"occurrences"`
	Revision    uint32         `gorm:"column:revision;not null;default:1" json:"revision"`
	NotifiedAt  time.Time      `gorm:"column:notified_at;type:datetime(6);not null;index:idx_notification_notified" json:"notifiedAt"`
	FirstSeen   time.Time      `gorm:"column:first_seen;type:datetime(6);not null" json:"firstSeen"`
	LastSeen    time.Time      `gorm:"column:last_seen;type:datetime(6);not null" json:"lastSeen"`
	ResolvedAt  *time.Time     `gorm:"column:resolved_at;type:datetime(6)" json:"resolvedAt"`
	HandledBy   *int           `gorm:"column:handled_by;type:int" json:"handledBy"`
	UpdateTime  types.FlexTime `gorm:"column:update_time;type:datetime;nullable;comment:更新时间;index:idx_notification_cleanup,priority:2" json:"updateTime"`
	types.SysBaseEntity
}

func (AdminNotification) TableName() string { return "mon_notification" }

// notification_id=0 保存当前管理员的全部已读水位,不指向一条通知.
type AdminNotificationRead struct {
	UserID         int       `gorm:"column:user_id;type:int;primaryKey"`
	NotificationID uint64    `gorm:"column:notification_id;primaryKey;index:idx_notification_read_notification"`
	ReadRevision   uint32    `gorm:"column:read_revision;not null;default:0"`
	ReadAt         time.Time `gorm:"column:read_at;type:datetime(6);not null"`
	types.SysBaseEntity
}

func (AdminNotificationRead) TableName() string { return "mon_notification_read" }

type AdminNotificationInput struct {
	Source, SourceLabel, Key, Level, Title, Content, ActionPath, ActionLabel string
}

// PublishAdminNotification 是跨业务的站内通知入口;Key 非空时合并故障,为空时保存独立事件.
// 提醒失败只记录错误,不回滚已经完成的业务操作.
func PublishAdminNotification(ctx context.Context, db *gorm.DB, input AdminNotificationInput) {
	kind, key := "issue", input.Key
	if key == "" {
		kind, key = "event", uuid.NewString()
	}
	err := db.WithContext(ctx).Exec("INSERT INTO `mon_notification` (`source`,`source_label`,`dedup_key`,`kind`,`level`,`title`,`content`,`action_path`,`action_label`,`state`,`occurrences`,`revision`,`notified_at`,`first_seen`,`last_seen`,`create_time`,`update_time`) VALUES (?,?,?,?,?,?,?,?,?,'open',1,1,UTC_TIMESTAMP(6),UTC_TIMESTAMP(6),UTC_TIMESTAMP(6),UTC_TIMESTAMP(),UTC_TIMESTAMP()) AS `incoming` ON DUPLICATE KEY UPDATE `source_label`=`incoming`.`source_label`,`level`=`incoming`.`level`,`title`=`incoming`.`title`,`content`=`incoming`.`content`,`action_path`=`incoming`.`action_path`,`action_label`=`incoming`.`action_label`,`revision`=`mon_notification`.`revision`+IF(`mon_notification`.`state`='resolved',1,0),`notified_at`=IF(`mon_notification`.`state`='resolved',UTC_TIMESTAMP(6),`mon_notification`.`notified_at`),`handled_by`=IF(`mon_notification`.`state`='resolved',NULL,`mon_notification`.`handled_by`),`state`=IF(`mon_notification`.`state`='resolved','open',`mon_notification`.`state`),`resolved_at`=NULL,`occurrences`=`mon_notification`.`occurrences`+1,`last_seen`=UTC_TIMESTAMP(6),`update_time`=UTC_TIMESTAMP()",
		input.Source, utils.TruncateRunes(input.SourceLabel, 64), key, kind, input.Level, utils.TruncateRunes(input.Title, 200), utils.TruncateRunes(input.Content, 4000), input.ActionPath, input.ActionLabel).Error
	if err != nil {
		logger.L.Errorf("[AdminNotification] publish failed source=%s key=%s: %+v", input.Source, key, err)
	}
}

func ResolveAdminNotification(ctx context.Context, db *gorm.DB, source, key string) {
	err := db.WithContext(ctx).Exec("UPDATE `mon_notification` SET `state`='resolved',`revision`=`revision`+1,`notified_at`=UTC_TIMESTAMP(6),`resolved_at`=UTC_TIMESTAMP(6),`last_seen`=UTC_TIMESTAMP(6),`update_time`=UTC_TIMESTAMP() WHERE `source`=? AND `dedup_key`=? AND `state`<>'resolved'", source, key).Error
	if err != nil {
		logger.L.Errorf("[AdminNotification] resolve failed source=%s key=%s: %+v", source, key, err)
	}
}

const notificationUnread = "((`a`.`read_at` IS NULL OR `n`.`notified_at`>`a`.`read_at`) AND COALESCE(`r`.`read_revision`,0)<`n`.`revision`)"

type adminNotificationRow struct {
	ID          string  `json:"id"`
	Source      string  `json:"source"`
	SourceLabel string  `gorm:"column:source_label" json:"sourceLabel"`
	Kind        string  `json:"kind"`
	Level       string  `json:"level"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	ActionPath  string  `gorm:"column:action_path" json:"actionPath"`
	ActionLabel string  `gorm:"column:action_label" json:"actionLabel"`
	State       string  `json:"state"`
	Occurrences uint64  `json:"occurrences"`
	Revision    uint32  `json:"revision"`
	FirstSeen   string  `gorm:"column:first_seen" json:"firstSeen"`
	LastSeen    string  `gorm:"column:last_seen" json:"lastSeen"`
	ResolvedAt  *string `gorm:"column:resolved_at" json:"resolvedAt"`
	Unread      bool    `json:"unread"`
}

type AdminNotificationHandler struct{ DB *gorm.DB }

func adminNotificationQuery(ctx context.Context, db *gorm.DB, userID int) *gorm.DB {
	return db.WithContext(ctx).Model(&AdminNotification{}).Table("mon_notification AS n").
		Joins("LEFT JOIN `mon_notification_read` AS `r` ON `r`.`notification_id`=`n`.`id` AND `r`.`user_id`=?", userID).
		Joins("LEFT JOIN `mon_notification_read` AS `a` ON `a`.`notification_id`=0 AND `a`.`user_id`=?", userID)
}

func (h *AdminNotificationHandler) Summary(c *gin.Context) {
	userID := c.GetInt(CtxUserID)
	var unread int64
	if err := adminNotificationQuery(c.Request.Context(), h.DB, userID).Where(notificationUnread).Count(&unread).Error; err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, gin.H{"unread": unread})
}

func (h *AdminNotificationHandler) List(c *gin.Context) {
	state, readStatus := c.Query("state"), c.DefaultQuery("readStatus", "all")
	if (state != "" && state != "open" && state != "handled" && state != "resolved") || (readStatus != "all" && readStatus != "unread" && readStatus != "read") {
		response.BadRequest(c, "通知筛选条件无效")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 1000 {
		response.BadRequest(c, "通知条数须为 1-1000")
		return
	}
	pageNum, err := strconv.Atoi(c.DefaultQuery("pageNum", "1"))
	if err != nil || pageNum < 1 || pageNum > 9007199254740 {
		response.BadRequest(c, "通知页码无效")
		return
	}
	sortField := c.DefaultQuery("orderByColumn", "id")
	sortColumn, validSort := map[string]string{"id": "id", "lastSeen": "last_seen", "occurrences": "occurrences", "resolvedAt": "resolved_at"}[sortField]
	direction := c.DefaultQuery("isAsc", "desc")
	if !validSort || (direction != "asc" && direction != "desc") {
		response.BadRequest(c, "通知排序条件无效")
		return
	}
	var beforeID uint64
	if before := c.Query("beforeId"); before != "" {
		beforeID, err = strconv.ParseUint(before, 10, 64)
		if err != nil || beforeID == 0 {
			response.BadRequest(c, "通知游标无效")
			return
		}
	}
	userID := c.GetInt(CtxUserID)
	query := adminNotificationQuery(c.Request.Context(), h.DB, userID)
	if state != "" {
		query = query.Where("`n`.`state`=?", state)
	}
	if readStatus == "unread" {
		query = query.Where(notificationUnread)
	} else if readStatus == "read" {
		query = query.Where("NOT " + notificationUnread)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		response.FromError(c, err)
		return
	}
	if beforeID != 0 {
		query = query.Where("`n`.`id`<?", beforeID)
	}
	query = query.Order(clause.OrderByColumn{Column: clause.Column{Table: "n", Name: sortColumn}, Desc: direction == "desc"})
	if sortField != "id" {
		query = query.Order(clause.OrderByColumn{Column: clause.Column{Table: "n", Name: "id"}, Desc: true})
	}
	rows := make([]adminNotificationRow, 0)
	fields := "CAST(`n`.`id` AS CHAR) AS `id`,`n`.`source`,`n`.`source_label`,`n`.`kind`,`n`.`level`,`n`.`title`,`n`.`content`,`n`.`action_path`,`n`.`action_label`,`n`.`state`,`n`.`occurrences`,`n`.`revision`,DATE_FORMAT(`n`.`first_seen`,'%Y-%m-%dT%H:%i:%s.%fZ') AS `first_seen`,DATE_FORMAT(`n`.`last_seen`,'%Y-%m-%dT%H:%i:%s.%fZ') AS `last_seen`,DATE_FORMAT(`n`.`resolved_at`,'%Y-%m-%dT%H:%i:%s.%fZ') AS `resolved_at`," + notificationUnread + " AS `unread`"
	if err := query.Select(fields).Limit(limit + 1).Offset((pageNum - 1) * limit).Scan(&rows).Error; err != nil {
		response.FromError(c, err)
		return
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	response.Ok(c, gin.H{"rows": rows, "total": total, "hasMore": hasMore})
}

func readAllAdminNotifications(ctx context.Context, db *gorm.DB, userID int) error {
	return db.WithContext(ctx).Exec("INSERT INTO `mon_notification_read` (`user_id`,`notification_id`,`read_revision`,`read_at`,`create_time`,`update_time`) VALUES (?,0,0,UTC_TIMESTAMP(6),UTC_TIMESTAMP(),UTC_TIMESTAMP()) AS `incoming` ON DUPLICATE KEY UPDATE `read_at`=GREATEST(`mon_notification_read`.`read_at`,`incoming`.`read_at`),`update_time`=UTC_TIMESTAMP()", userID).Error
}

func readAdminNotification(ctx context.Context, db *gorm.DB, userID int, id uint64, revision uint32) error {
	return db.WithContext(ctx).Exec("INSERT INTO `mon_notification_read` (`user_id`,`notification_id`,`read_revision`,`read_at`,`create_time`,`update_time`) SELECT ?,`n`.`id`,LEAST(?,`n`.`revision`),UTC_TIMESTAMP(6),UTC_TIMESTAMP(),UTC_TIMESTAMP() FROM `mon_notification` AS `n` WHERE `n`.`id`=? ON DUPLICATE KEY UPDATE `read_revision`=GREATEST(`mon_notification_read`.`read_revision`,VALUES(`read_revision`)),`read_at`=UTC_TIMESTAMP(6),`update_time`=UTC_TIMESTAMP()", userID, revision, id).Error
}

func handleAdminNotification(ctx context.Context, db *gorm.DB, userID int, id uint64, revision uint32) (bool, error) {
	result := db.WithContext(ctx).Model(&AdminNotification{}).Where("`id`=? AND `revision`=? AND `state`=?", id, revision, "open").Updates(map[string]interface{}{
		"state": "handled", "handled_by": userID, "update_time": gorm.Expr("UTC_TIMESTAMP()"),
	})
	return result.RowsAffected > 0, result.Error
}

func deleteAdminNotifications(ctx context.Context, db *gorm.DB, id uint64) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		notifications := tx.Where("`id` > ?", 0)
		receipts := tx.Where("`notification_id` > ?", 0)
		if id != 0 {
			notifications = tx.Where("`id` = ?", id)
			receipts = tx.Where("`notification_id` = ?", id)
		}
		if err := notifications.Delete(&AdminNotification{}).Error; err != nil {
			return err
		}
		return receipts.Delete(&AdminNotificationRead{}).Error
	})
}

func (h *AdminNotificationHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "通知无效")
		return
	}
	if err := deleteAdminNotifications(c.Request.Context(), h.DB, id); err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, nil)
}

func (h *AdminNotificationHandler) Clear(c *gin.Context) {
	if err := deleteAdminNotifications(c.Request.Context(), h.DB, 0); err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, nil)
}

func (h *AdminNotificationHandler) ReadAll(c *gin.Context) {
	err := readAllAdminNotifications(c.Request.Context(), h.DB, c.GetInt(CtxUserID))
	if err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, nil)
}

func (h *AdminNotificationHandler) Read(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	var input struct {
		Revision uint32 `json:"revision" binding:"required,min=1"`
	}
	if err != nil || id == 0 || c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "通知或版本无效")
		return
	}
	err = readAdminNotification(c.Request.Context(), h.DB, c.GetInt(CtxUserID), id, input.Revision)
	if err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, nil)
}

func (h *AdminNotificationHandler) Handle(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	var input struct {
		Revision uint32 `json:"revision" binding:"required,min=1"`
	}
	if err != nil || id == 0 || c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "通知或版本无效")
		return
	}
	handled, err := handleAdminNotification(c.Request.Context(), h.DB, c.GetInt(CtxUserID), id, input.Revision)
	if err != nil {
		response.FromError(c, err)
		return
	}
	if !handled {
		response.BadRequest(c, "通知状态已更新,请刷新后重试")
		return
	}
	response.Ok(c, nil)
}

func cleanupAdminNotifications(work context.Context, db *gorm.DB) error {
	for batch := 0; batch < 10; batch++ {
		var ids []uint64
		if err := db.WithContext(work).Raw("SELECT `id` FROM `mon_notification` WHERE `state` IN ('handled','resolved') AND `update_time`<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 30 DAY) ORDER BY `update_time` LIMIT 500").Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := db.WithContext(work).Transaction(func(tx *gorm.DB) error {
			// 先锁定仍然过期的行,避免删除刚被新故障刷新的通知.
			var locked []uint64
			if err := tx.Raw("SELECT `id` FROM `mon_notification` WHERE `id` IN ? AND `state` IN ('handled','resolved') AND `update_time`<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 30 DAY) FOR UPDATE", ids).Scan(&locked).Error; err != nil {
				return err
			}
			if len(locked) == 0 {
				return nil
			}
			if err := tx.Exec("DELETE FROM `mon_notification_read` WHERE `notification_id` IN ?", locked).Error; err != nil {
				return err
			}
			return tx.Exec("DELETE FROM `mon_notification` WHERE `id` IN ?", locked).Error
		}); err != nil {
			return err
		}
	}
	return nil
}

func StartAdminNotificationCleanup(db *gorm.DB) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				err := rds.WithLock(ctx, rds.Client, AdminNotificationCleanupKey, AdminNotificationRedisKeyTTL, func(work context.Context) error { return cleanupAdminNotifications(work, db) })
				if err != nil && !errors.Is(err, rds.ErrLockNotAcquired) && !errors.Is(err, context.Canceled) {
					logger.L.Errorf("[AdminNotification] cleanup failed: %+v", err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
