package image

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

type ImageRepo struct {
	db *gorm.DB
}

func NewImageRepo(db *gorm.DB) *ImageRepo {
	return &ImageRepo{db: db}
}

func (r *ImageRepo) Create(ctx context.Context, record *Image) error {
	if err := r.db.WithContext(ctx).Create(record).Error; err != nil {
		return err
	}
	if record.ID <= 0 {
		return fmt.Errorf("image insert did not return a positive ID")
	}
	return nil
}
