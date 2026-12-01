package comment

import (
	"context"
	"errors"

	"backend/internal/note"
	"backend/internal/notification"

	"gorm.io/gorm"
)

type CommentRepo struct {
	db *gorm.DB
}

func NewCommentRepo(db *gorm.DB) *CommentRepo {
	return &CommentRepo{db: db}
}

func (r *CommentRepo) checkNoteExists(ctx context.Context, noteID int) error {
	var target note.Note
	err := r.db.WithContext(ctx).Select("id").Where("id = ?", noteID).Take(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return note.ErrNoteNotFound
	}
	return err
}

func (r *CommentRepo) createWithOutbox(ctx context.Context, record *Comment) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(record).Error; err != nil {
			return err
		}
		return tx.Create(&notification.CommentOutbox{CommentID: record.ID}).Error
	})
}

func (r *CommentRepo) listAll(ctx context.Context, noteID int) ([]ListItem, error) {
	// 初始化空切片，保证没有评论时响应为 []。
	items := make([]ListItem, 0)
	err := r.db.WithContext(ctx).Model(&Comment{}).Select("id", "author_id", "content", "created_at").
		Where("note_id = ?", noteID).Order("created_at ASC").Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *CommentRepo) deleteOwned(ctx context.Context, commentID, authorID int) (int64, error) {
	// 作者校验和删除使用同一条语句。
	result := r.db.WithContext(ctx).
		Where("id = ? AND author_id = ?", commentID, authorID).Delete(&Comment{})
	return result.RowsAffected, result.Error
}
