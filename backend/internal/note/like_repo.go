package note

import (
	"context"
	"errors"
	"fmt"

	"backend/internal/notification"

	"gorm.io/gorm"
)

func (r *NoteRepo) isLiked(ctx context.Context, noteID, userID int) (bool, error) {
	// 软删期间仍保留点赞关系，用同一条 SQL 排除已软删的笔记。
	var relation NoteLike
	result := r.db.WithContext(ctx).Select("note_likes.note_id").
		Joins("JOIN notes ON notes.id = note_likes.note_id AND notes.deleted_at IS NULL").
		Where("note_likes.note_id = ? AND note_likes.user_id = ?", noteID, userID).Limit(1).Find(&relation)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func (r *NoteRepo) checkNoteExistsForLike(ctx context.Context, noteID int) error {
	var record Note
	err := r.db.WithContext(ctx).
		Select("id").Where("id = ?", noteID).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNoteNotFound
	}
	return err
}

func (r *NoteRepo) createLike(ctx context.Context, noteID, userID int) (bool, error) {
	err := r.db.WithContext(ctx).Create(&NoteLike{NoteID: noteID, UserID: userID}).Error
	// note_likes 只有 (note_id, user_id) 联合主键会产生重复键冲突。
	if isDuplicateKey(err) {
		return false, nil
	}
	return err == nil, err
}

func (r *NoteRepo) incrementLikesCount(ctx context.Context, noteID int) error {
	result := r.db.WithContext(ctx).Model(&Note{}).Where("id = ?", noteID).
		UpdateColumn("likes_count", gorm.Expr("likes_count + ?", 1))
	if result.Error != nil {
		return result.Error
	}
	// 普通读取后笔记可能已被删除。返回错误，让事务回滚新点赞关系。
	if result.RowsAffected == 0 {
		return ErrNoteNotFound
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("updating note %d likes_count affected %d rows", noteID, result.RowsAffected)
	}
	return nil
}

func (r *NoteRepo) enqueueLikeNotification(ctx context.Context, noteID, userID int) error {
	return r.db.WithContext(ctx).Create(&notification.LikeOutbox{NoteID: noteID, SenderID: userID}).Error
}

func (r *NoteRepo) deleteLike(ctx context.Context, noteID, userID int) (bool, error) {
	result := r.db.WithContext(ctx).Where("note_id = ? AND user_id = ?", noteID, userID).Delete(&NoteLike{})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected > 1 {
		return false, fmt.Errorf("deleting note %d like for user %d affected %d rows", noteID, userID, result.RowsAffected)
	}
	return result.RowsAffected == 1, nil
}

func (r *NoteRepo) decrementLikesCount(ctx context.Context, noteID int) error {
	// 把非负条件和原子减一放在同一条 SQL，由数据库检查当前值。
	result := r.db.WithContext(ctx).Model(&Note{}).Where("id = ? AND likes_count > 0", noteID).
		UpdateColumn("likes_count", gorm.Expr("likes_count - ?", 1))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errLikeCountNotDecremented
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("decrementing note %d likes_count affected %d rows", noteID, result.RowsAffected)
	}
	return nil
}
