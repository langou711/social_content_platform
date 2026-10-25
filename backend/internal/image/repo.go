package image

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

type VideoRepo struct {
	db *gorm.DB
}

func NewVideoRepo(db *gorm.DB) *VideoRepo {
	return &VideoRepo{db: db}
}

func (r *VideoRepo) Create(ctx context.Context, record *Image) error {
	if err := r.db.WithContext(ctx).Create(record).Error; err != nil {
		return err
	}
	if record.ID <= 0 {
		return fmt.Errorf("image insert did not return a positive ID")
	}
	return nil
}
