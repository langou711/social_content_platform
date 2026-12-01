package note

import (
	"context"
	"errors"
	"fmt"

	noteimage "backend/internal/image"
	"backend/internal/timeline"
	"backend/internal/user"

	drivermysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type NoteRepo struct {
	db *gorm.DB
}

func NewNoteRepo(db *gorm.DB) *NoteRepo {
	return &NoteRepo{db: db}
}

func (r *NoteRepo) WithTransaction(ctx context.Context, fn func(*NoteRepo) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&NoteRepo{db: tx})
	})
}

func (r *NoteRepo) softDeleteOwned(ctx context.Context, noteID, authorID int) (int64, error) {
	// GORM 为软删除补上 deleted_at IS NULL，并只更新 deleted_at。
	result := r.db.WithContext(ctx).Where("id = ? AND author_id = ?", noteID, authorID).Delete(&Note{})
	return result.RowsAffected, result.Error
}

func (r *NoteRepo) FindImagesByIDs(ctx context.Context, imageIDs []int) ([]noteimage.Image, error) {
	var images []noteimage.Image
	if err := r.db.WithContext(ctx).Where("id IN ?", imageIDs).Find(&images).Error; err != nil {
		return nil, err
	}
	return images, nil
}

func (r *NoteRepo) FindDetailByID(ctx context.Context, noteID int) (*NoteDetailResponse, error) {
	var record Note
	if err := r.db.WithContext(ctx).Where("id = ?", noteID).First(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: %d", ErrNoteNotFound, noteID)
		}
		return nil, fmt.Errorf("read note %d: %w", noteID, err)
	}

	var author user.User
	if err := r.db.WithContext(ctx).Where("id = ?", record.AuthorID).First(&author).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: author for note %d does not exist", ErrInvalidNoteData, noteID)
		}
		return nil, fmt.Errorf("read author for note %d: %w", noteID, err)
	}

	var noteImages []NoteImage
	if err := r.db.WithContext(ctx).Where("note_id = ?", noteID).Order("position ASC").Find(&noteImages).Error; err != nil {
		return nil, fmt.Errorf("read image relations for note %d: %w", noteID, err)
	}
	if len(noteImages) == 0 {
		return nil, fmt.Errorf("%w: note %d has no image relations", ErrInvalidNoteData, noteID)
	}
	imageIDs := make([]int, 0, len(noteImages))
	for _, relation := range noteImages {
		imageIDs = append(imageIDs, relation.ImageID)
	}
	var imageRecords []noteimage.Image
	if err := r.db.WithContext(ctx).Where("id IN ?", imageIDs).Find(&imageRecords).Error; err != nil {
		return nil, fmt.Errorf("read images for note %d: %w", noteID, err)
	}
	imagesByID := make(map[int]noteimage.Image, len(imageRecords))
	for _, image := range imageRecords {
		imagesByID[image.ID] = image
	}
	images := make([]NoteDetailImage, 0, len(noteImages))
	for _, relation := range noteImages {
		image, exists := imagesByID[relation.ImageID]
		if !exists || image.URL == "" {
			return nil, fmt.Errorf("%w: image relation %d for note %d is incomplete", ErrInvalidNoteData, relation.ImageID, noteID)
		}
		images = append(images, NoteDetailImage{ID: image.ID, URL: image.URL})
	}

	var noteTags []NoteTag
	if err := r.db.WithContext(ctx).Where("note_id = ?", noteID).Find(&noteTags).Error; err != nil {
		return nil, fmt.Errorf("read tag relations for note %d: %w", noteID, err)
	}
	tags := make([]string, 0, len(noteTags))
	if len(noteTags) > 0 {
		tagIDs := make([]int, 0, len(noteTags))
		for _, relation := range noteTags {
			tagIDs = append(tagIDs, relation.TagID)
		}
		var tagRecords []Tag
		if err := r.db.WithContext(ctx).Where("id IN ?", tagIDs).Find(&tagRecords).Error; err != nil {
			return nil, fmt.Errorf("read tags for note %d: %w", noteID, err)
		}
		tagsByID := make(map[int]Tag, len(tagRecords))
		for _, tag := range tagRecords {
			tagsByID[tag.ID] = tag
		}
		for _, relation := range noteTags {
			tag, exists := tagsByID[relation.TagID]
			if !exists || tag.Name == "" {
				return nil, fmt.Errorf("%w: tag relation %d for note %d is incomplete", ErrInvalidNoteData, relation.TagID, noteID)
			}
			tags = append(tags, tag.Name)
		}
	}

	detail := &NoteDetailResponse{
		ID:          record.ID,
		Title:       record.Title,
		Description: record.Description,
		CreatedAt:   record.CreatedAt,
		Author: NoteDetailAuthor{
			ID:        author.ID,
			Username:  author.Username,
			AvatarURL: author.AvatarURL,
		},
		Images: images,
		Tags:   tags,
	}
	if err := validateDetailResponse(detail, noteID); err != nil {
		return nil, fmt.Errorf("%w: note %d: %v", ErrInvalidNoteData, noteID, err)
	}
	return detail, nil
}

func (r *NoteRepo) CreateNote(ctx context.Context, record *Note) error {
	if err := r.db.WithContext(ctx).Create(record).Error; err != nil {
		return err
	}
	//gpt好喜欢防御性编程
	if record.ID <= 0 {
		return errors.New("note insert did not return a positive ID")
	}
	return nil
}

func (r *NoteRepo) CreateNoteImage(ctx context.Context, record *NoteImage) error {
	return r.db.WithContext(ctx).Create(record).Error
}

func (r *NoteRepo) createTimelineOutbox(ctx context.Context, event *timeline.Outbox) error {
	return r.db.WithContext(ctx).Create(event).Error
}

func (r *NoteRepo) CreateNoteTags(ctx context.Context, records []NoteTag) error {
	return r.db.WithContext(ctx).Create(&records).Error
}

func (r *NoteRepo) CreateOrFindTag(ctx context.Context, name string) (*Tag, error) {
	tag := &Tag{Name: name}
	if err := r.db.WithContext(ctx).Create(tag).Error; err != nil {
		if !isDuplicateKey(err) {
			return nil, err
		}
		// FOR UPDATE是当前读，能在MySQL默认RR隔离级别下看到并发提交的同名标签。
		err = r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("name = ?", name).First(tag).Error
		if err != nil {
			return nil, err
		}
	}
	if tag.ID <= 0 {
		return nil, errors.New("tag lookup or insert did not return a positive ID")
	}
	return tag, nil
}

func isDuplicateKey(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var mysqlErr *drivermysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
