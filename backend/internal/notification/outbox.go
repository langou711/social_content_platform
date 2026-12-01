package notification

import (
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
)

func pollOutbox(ctx context.Context, dispatch func() error) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := dispatch(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return ctx.Err()
}

func dispatchBatch(ctx context.Context, db *gorm.DB, publish func(commentEvent) error) error {
	return dispatchOutbox(ctx, db, publish, func(entry CommentOutbox) (uint64, commentEvent) {
		return entry.ID, commentEvent{CommentID: entry.CommentID}
	})
}

func dispatchLikeBatch(ctx context.Context, db *gorm.DB, publish func(likeEvent) error) error {
	return dispatchOutbox(ctx, db, publish, func(entry LikeOutbox) (uint64, likeEvent) {
		return entry.ID, likeEvent{NoteID: entry.NoteID, SenderID: entry.SenderID}
	})
}

func dispatchOutbox[Row, Event any](ctx context.Context, db *gorm.DB, publish func(Event) error, eventFrom func(Row) (uint64, Event)) error {
	var pending []Row
	if err := db.WithContext(ctx).Order("id ASC").Limit(100).Find(&pending).Error; err != nil {
		log.Printf("查询 %T 失败: %v", pending, err)
		return nil
	}
	for _, entry := range pending {
		if err := ctx.Err(); err != nil {
			return err
		}
		id, event := eventFrom(entry)
		if err := publish(event); err != nil {
			// 结束当前连接的投递，保留记录供重连后再次发送。
			return fmt.Errorf("投递 %T %d 失败，保留记录: %w", entry, id, err)
		}
		if err := db.WithContext(ctx).Delete(&entry).Error; err != nil {
			log.Printf("删除 %T %d 失败: %v", entry, id, err)
		}
	}
	return nil
}
