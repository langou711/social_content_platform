package notification

import (
	"context"

	"gorm.io/gorm"
)

type NotificationRepo struct {
	db *gorm.DB
}

func NewNotificationRepo(db *gorm.DB) *NotificationRepo {
	return &NotificationRepo{db: db}
}

func (r *NotificationRepo) listByRecipient(ctx context.Context, recipientID, limit int) ([]ListItem, error) {
	// 两个来源都先按收件人过滤，再用同一个排序和上限截取混合结果。
	items := make([]ListItem, 0)
	err := r.db.WithContext(ctx).Raw(`
		SELECT id, type, comment_id, note_id, sender_id, created_at
		FROM (
			SELECT id, 'comment' AS type, comment_id, note_id, sender_id, created_at
			FROM comment_notifications WHERE recipient_id = ?
			UNION ALL
			SELECT id, 'like' AS type, NULL AS comment_id, note_id, sender_id, created_at
			FROM like_notifications WHERE recipient_id = ?
		) AS notifications
		ORDER BY created_at DESC, id DESC, type ASC
		LIMIT ?`, recipientID, recipientID, limit).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}
