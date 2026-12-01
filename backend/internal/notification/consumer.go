package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

func handleDelivery(ctx context.Context, db *gorm.DB, delivery amqp.Delivery) error {
	var event commentEvent
	if err := json.Unmarshal(delivery.Body, &event); err != nil || event.CommentID <= 0 {
		log.Printf("跳过无效的评论通知消息: %v", err)
		return delivery.Ack(false)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := saveNotification(writeCtx, db, event.CommentID)
	cancel()
	if err != nil {
		err = fmt.Errorf("保存评论 %d 的通知: %w", event.CommentID, err)
	}
	return finishDelivery(ctx, delivery, err)
}

func handleLikeDelivery(ctx context.Context, db *gorm.DB, delivery amqp.Delivery) error {
	var event likeEvent
	if err := json.Unmarshal(delivery.Body, &event); err != nil || event.NoteID <= 0 || event.SenderID <= 0 {
		log.Printf("跳过无效的点赞通知消息: %v", err)
		return delivery.Ack(false)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := saveLikeNotification(writeCtx, db, event)
	cancel()
	if err != nil {
		err = fmt.Errorf("保存用户 %d 给笔记 %d 点赞的通知: %w", event.SenderID, event.NoteID, err)
	}
	return finishDelivery(ctx, delivery, err)
}

func finishDelivery(ctx context.Context, delivery amqp.Delivery, err error) error {
	if err != nil {
		log.Printf("通知落库失败，稍后重新入队: %v", err)
		if err := waitRetry(ctx, time.Second); err != nil {
			// 关闭连接时，RabbitMQ 会重新入队未确认的投递。
			return err
		}
		return delivery.Nack(false, true)
	}
	return delivery.Ack(false)
}

func saveLikeNotification(ctx context.Context, db *gorm.DB, event likeEvent) error {
	// 事件记录已发生的点赞，查询只检查笔记与作者，取消点赞不影响历史通知。
	return db.WithContext(ctx).Exec(`
		INSERT INTO like_notifications (note_id, sender_id, recipient_id, created_at)
		SELECT n.id, ?, n.author_id, ?
		FROM notes AS n
		WHERE n.id = ? AND n.deleted_at IS NULL AND n.author_id <> ?
		ON DUPLICATE KEY UPDATE note_id = like_notifications.note_id`,
		event.SenderID, db.NowFunc(), event.NoteID, event.SenderID).Error
}

func saveNotification(ctx context.Context, db *gorm.DB, commentID int) error {
	// 由同一条语句筛选有效目标并写入。本人的评论以及找不到目标的消息不会插入通知。
	// 唯一键冲突时保留原记录，包括首次写入的创建时间。
	return db.WithContext(ctx).Exec(`
		INSERT INTO comment_notifications (comment_id, note_id, sender_id, recipient_id, created_at)
		SELECT c.id, c.note_id, c.author_id, n.author_id, ?
		FROM comments AS c
		JOIN notes AS n ON n.id = c.note_id AND n.deleted_at IS NULL
		WHERE c.id = ? AND c.author_id <> n.author_id
		ON DUPLICATE KEY UPDATE comment_id = comment_notifications.comment_id`, db.NowFunc(), commentID).Error
}
