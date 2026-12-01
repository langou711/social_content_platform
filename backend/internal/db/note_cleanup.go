package db

import (
	"context"
	"log"
	"time"

	"backend/internal/comment"
	"backend/internal/note"

	"gorm.io/gorm"
)

const (
	noteCleanupInterval  = 12 * time.Hour
	noteDeletedRetention = 12 * time.Hour
	noteCleanupBatchSize = 100
)

// RunNoteCleanup 在 API 进程内串行执行清理，每轮使用固定的截止时间。
func RunNoteCleanup(ctx context.Context, database *gorm.DB) {
	ticker := time.NewTicker(noteCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := purgeDeletedNotes(ctx, database, time.Now()); err != nil && ctx.Err() == nil {
				log.Printf("query deleted notes for cleanup: %v", err)
			}
		}
	}
}

func purgeDeletedNotes(ctx context.Context, database *gorm.DB, startedAt time.Time) error {
	cutoff := startedAt.Add(-noteDeletedRetention)
	lastID := 0
	for {
		var ids []int
		if err := database.WithContext(ctx).Unscoped().Model(&note.Note{}).
			Where("deleted_at <= ? AND id > ?", cutoff, lastID).
			Order("id ASC").Limit(noteCleanupBatchSize).Pluck("id", &ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := purgeDeletedNote(ctx, database, id, cutoff); err != nil {
				log.Printf("purge deleted note %d: %v", id, err)
			}
			// 失败的笔记留到下一轮，当前轮继续处理后续 ID。
			lastID = id
		}
		if len(ids) < noteCleanupBatchSize {
			return nil
		}
	}
}

func purgeDeletedNote(ctx context.Context, database *gorm.DB, noteID int, cutoff time.Time) error {
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 条件硬删抢占该笔记。其他进程先删或笔记不再符合条件时，跳过关联。
		result := tx.Unscoped().Where("id = ? AND deleted_at <= ?", noteID, cutoff).Delete(&note.Note{})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		for _, association := range []any{&note.NoteImage{}, &note.NoteTag{}, &note.NoteLike{}, &comment.Comment{}} {
			if err := tx.Where("note_id = ?", noteID).Delete(association).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
