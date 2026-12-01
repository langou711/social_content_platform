package timeline

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
)

// Outbox 保存尚未投递的发布时间线事件。记录存在即表示仍可在下一轮投递。
type Outbox struct {
	ID          uint64 `gorm:"primaryKey"`
	NoteID      int    `gorm:"not null"`
	CreatedAtMS int64  `gorm:"not null;index"`
}

// Event 是 RabbitMQ 消息体，重试时沿用首次发布保存的值。
type Event struct {
	NoteID      int   `json:"note_id"`
	CreatedAtMS int64 `json:"created_at_ms"`
}

func pollOutbox(ctx context.Context, db *gorm.DB, publish func(Event) error) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		dispatchBatch(ctx, db, publish)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func dispatchBatch(ctx context.Context, db *gorm.DB, publish func(Event) error) {
	var pending []Outbox
	if err := db.WithContext(ctx).Order("created_at_ms ASC, id ASC").Limit(100).Find(&pending).Error; err != nil {
		log.Printf("查询待投递的时间线 Outbox 失败: %v", err)
		return
	}
	for _, msg := range pending {
		if ctx.Err() != nil {
			return
		}
		if err := publish(Event{NoteID: msg.NoteID, CreatedAtMS: msg.CreatedAtMS}); err != nil {
			log.Printf("投递时间线消息失败，保留 Outbox id=%d: %v", msg.ID, err)
			continue
		}
		// 沿用已确认的规则，发送返回 nil 即尝试删除。删除失败的记录下轮仍可能投递。
		if err := db.WithContext(ctx).Delete(&msg).Error; err != nil {
			log.Printf("删除时间线 Outbox id=%d 失败: %v", msg.ID, err)
		}
	}
}
