package db

import (
	"backend/internal/comment"
	noteimage "backend/internal/image"
	"backend/internal/note"
	"backend/internal/notification"
	"backend/internal/timeline"
	"backend/internal/user"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func NewDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	return db, nil
}

// AutoMigrate 根据项目模型同步表结构，不插入业务数据。
func AutoMigrate(database *gorm.DB) error {
	return database.AutoMigrate(
		&user.User{},
		&noteimage.Image{},
		&note.Note{},
		&comment.Comment{},
		&note.NoteLike{},
		&note.NoteImage{},
		&note.Tag{},
		&note.NoteTag{},
		&timeline.Outbox{},
		&notification.CommentOutbox{},
		&notification.CommentNotification{},
		&notification.LikeOutbox{},
		&notification.LikeNotification{},
	)
}
