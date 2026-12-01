package feed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"backend/internal/image"
	"backend/internal/note"
	"backend/internal/user"
	"gorm.io/gorm"
)

type FeedRepo struct{ db *gorm.DB }

func NewFeedRepo(db *gorm.DB) *FeedRepo { return &FeedRepo{db: db} }

// latestNotes 仅按创建时间倒序分页；相同时间的笔记跨页时可能遗漏。
func (r *FeedRepo) latestNotes(ctx context.Context, limit int, before int64) ([]note.Note, error) {
	var records []note.Note
	q := r.db.WithContext(ctx).Order("created_at DESC").Limit(limit)
	if before > 0 {
		q = q.Where("created_at < ?", time.UnixMilli(before))
	}
	if err := q.Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// listItem 允许跳过索引中已不存在的笔记；其他数据库错误需要上抛。
func (r *FeedRepo) listItem(ctx context.Context, id int) (*ListNote, error) {
	var n note.Note
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&n).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	items, err := r.listItemsForNotes(ctx, []note.Note{n})
	if err != nil {
		return nil, err
	}
	return &items[0], nil
}

// listItemsForNotes 批量读取关联，再按笔记原顺序组装；缺少必要关联时返回数据异常。
func (r *FeedRepo) listItemsForNotes(ctx context.Context, notes []note.Note) ([]ListNote, error) {
	items := make([]ListNote, 0, len(notes))
	if len(notes) == 0 {
		return items, nil
	}
	authorIDs, noteIDs := make([]int, 0, len(notes)), make([]int, 0, len(notes))
	seenAuthors, seenNotes := make(map[int]bool), make(map[int]bool)
	for _, n := range notes {
		if !seenAuthors[n.AuthorID] {
			authorIDs = append(authorIDs, n.AuthorID)
			seenAuthors[n.AuthorID] = true
		}
		if !seenNotes[n.ID] {
			noteIDs = append(noteIDs, n.ID)
			seenNotes[n.ID] = true
		}
	}
	var authors []user.User
	if err := r.db.WithContext(ctx).Where("id IN ?", authorIDs).Find(&authors).Error; err != nil {
		return nil, err
	}
	authorsByID := make(map[int]user.User, len(authors))
	for _, author := range authors {
		authorsByID[author.ID] = author
	}
	var relations []note.NoteImage
	if err := r.db.WithContext(ctx).Where("note_id IN ? AND position = ?", noteIDs, 0).Find(&relations).Error; err != nil {
		return nil, err
	}
	relationsByNote := make(map[int]note.NoteImage, len(relations))
	imageIDs := make([]int, 0, len(relations))
	seenImages := make(map[int]bool)
	for _, rel := range relations {
		relationsByNote[rel.NoteID] = rel
		if !seenImages[rel.ImageID] {
			imageIDs = append(imageIDs, rel.ImageID)
			seenImages[rel.ImageID] = true
		}
	}
	var images []image.Image
	if len(imageIDs) > 0 {
		if err := r.db.WithContext(ctx).Where("id IN ?", imageIDs).Find(&images).Error; err != nil {
			return nil, err
		}
	}
	imagesByID := make(map[int]image.Image, len(images))
	for _, img := range images {
		imagesByID[img.ID] = img
	}
	for _, n := range notes {
		a, ok := authorsByID[n.AuthorID]
		if !ok {
			return nil, fmt.Errorf("%w: author for note %d", note.ErrInvalidNoteData, n.ID)
		}
		rel, ok := relationsByNote[n.ID]
		if !ok {
			return nil, fmt.Errorf("%w: cover for note %d", note.ErrInvalidNoteData, n.ID)
		}
		img, ok := imagesByID[rel.ImageID]
		if !ok {
			return nil, fmt.Errorf("%w: image for note %d", note.ErrInvalidNoteData, n.ID)
		}
		item := ListNote{ID: n.ID, Title: n.Title, CreatedAt: n.CreatedAt, CoverURL: img.URL, Author: ListAuthor{ID: a.ID, Username: a.Username, AvatarURL: a.AvatarURL}}
		if !validListNote(item, n.ID) {
			return nil, fmt.Errorf("%w: note %d", note.ErrInvalidNoteData, n.ID)
		}
		items = append(items, item)
	}
	return items, nil
}
