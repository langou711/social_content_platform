package comment

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"backend/internal/note"
)

var (
	errInvalidComment   = errors.New("invalid comment")
	errInvalidCommentID = errors.New("invalid comment id")
	errCommentNotFound  = errors.New("comment not found")
)

type CommentService struct {
	repo *CommentRepo
}

func NewCommentService(repo *CommentRepo) *CommentService {
	return &CommentService{repo: repo}
}

func (s *CommentService) Publish(ctx context.Context, authorID int, request PublishRequest) (int, error) {
	content := strings.TrimSpace(request.Content)
	if request.NoteID <= 0 || content == "" {
		return 0, errInvalidComment
	}
	if err := s.repo.checkNoteExists(ctx, request.NoteID); err != nil {
		return 0, err
	}
	record := Comment{NoteID: request.NoteID, AuthorID: authorID, Content: content}
	// 评论与待投递事件一起提交后，才返回数据库生成的评论 ID。
	if err := s.repo.createWithOutbox(ctx, &record); err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (s *CommentService) ListAll(ctx context.Context, noteID int) ([]ListItem, error) {
	if noteID <= 0 {
		return nil, note.ErrInvalidNoteID
	}
	// 先查笔记，以区分笔记不存在和笔记暂时没有评论。
	if err := s.repo.checkNoteExists(ctx, noteID); err != nil {
		return nil, err
	}
	return s.repo.listAll(ctx, noteID)
}

func (s *CommentService) Delete(ctx context.Context, authorID, commentID int) error {
	if commentID <= 0 {
		return errInvalidCommentID
	}
	affected, err := s.repo.deleteOwned(ctx, commentID, authorID)
	if err != nil {
		return err
	}
	switch affected {
	case 0:
		return errCommentNotFound
	case 1:
		return nil
	default:
		return fmt.Errorf("deleting comment %d affected %d rows", commentID, affected)
	}
}
