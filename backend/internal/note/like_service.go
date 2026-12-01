package note

import (
	"context"
	"errors"
)

var errLikeCountNotDecremented = errors.New("note likes_count could not be decremented")

func (s *NoteService) IsLiked(ctx context.Context, userID, noteID int) (bool, error) {
	if noteID <= 0 {
		return false, ErrInvalidNoteID
	}
	return s.noteRepo.isLiked(ctx, noteID, userID)
}

func (s *NoteService) Like(ctx context.Context, userID, noteID int) error {
	if noteID <= 0 {
		return ErrInvalidNoteID
	}
	return s.noteRepo.WithTransaction(ctx, func(txRepo *NoteRepo) error {
		if err := txRepo.checkNoteExistsForLike(ctx, noteID); err != nil {
			return err
		}
		created, err := txRepo.createLike(ctx, noteID, userID)
		if err != nil || !created {
			return err
		}
		// 新关系、计数和待投递事件在同一事务内提交。
		if err := txRepo.incrementLikesCount(ctx, noteID); err != nil {
			return err
		}
		return txRepo.enqueueLikeNotification(ctx, noteID, userID)
	})
}

func (s *NoteService) Unlike(ctx context.Context, userID, noteID int) error {
	if noteID <= 0 {
		return ErrInvalidNoteID
	}
	err := s.noteRepo.WithTransaction(ctx, func(txRepo *NoteRepo) error {
		if err := txRepo.checkNoteExistsForLike(ctx, noteID); err != nil {
			return err
		}
		deleted, err := txRepo.deleteLike(ctx, noteID, userID)
		if err != nil || !deleted {
			return err
		}
		return txRepo.decrementLikesCount(ctx, noteID)
	})
	if !errors.Is(err, errLikeCountNotDecremented) {
		return err
	}
	// 删除已回滚。用事务外的新查询区分笔记已删除与仍存在但计数异常。
	if err := s.noteRepo.checkNoteExistsForLike(ctx, noteID); err != nil {
		return err
	}
	return errLikeCountNotDecremented
}
