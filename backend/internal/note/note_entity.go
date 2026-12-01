package note

import (
	"time"

	"gorm.io/gorm"
)

type GetDetailRequest struct {
	ID int `json:"id"`
}

type NoteDetailResponse struct {
	ID          int               `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	CreatedAt   time.Time         `json:"created_at"`
	Author      NoteDetailAuthor  `json:"author"`
	Images      []NoteDetailImage `json:"images"`
	Tags        []string          `json:"tags"`
}

type NoteDetailAuthor struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

type NoteDetailImage struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}

type Note struct {
	ID          int            `gorm:"primaryKey" json:"id"`
	AuthorID    int            `gorm:"column:author_id;not null;index" json:"author_id"`
	Title       string         `gorm:"size:60;not null" json:"title"`
	Description string         `gorm:"type:text;not null" json:"description"`
	CreatedAt   time.Time      `gorm:"not null;autoCreateTime" json:"created_at"`
	LikesCount  int64          `gorm:"not null;default:0" json:"-"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

type DeleteRequest struct {
	NoteID int `json:"note_id"`
}

type DeleteResponse struct {
	Deleted bool `json:"deleted"`
}

// NoteLike 的联合主键保证同一个用户对同一篇笔记最多有一条关系。
type NoteLike struct {
	NoteID int `gorm:"primaryKey;autoIncrement:false"`
	UserID int `gorm:"primaryKey;autoIncrement:false"`
}

type LikeRequest struct {
	NoteID int `json:"note_id"`
}

type LikeResponse struct {
	Liked bool `json:"liked"`
}

type NoteImage struct {
	NoteID   int `gorm:"primaryKey;autoIncrement:false;uniqueIndex:idx_note_images_note_position,priority:1" json:"note_id"`
	ImageID  int `gorm:"primaryKey;autoIncrement:false" json:"image_id"`
	Position int `gorm:"not null;uniqueIndex:idx_note_images_note_position,priority:2" json:"position"`
}

type Tag struct {
	ID   int    `gorm:"primaryKey" json:"id"`
	Name string `gorm:"type:varchar(80);not null;uniqueIndex;collate:utf8mb4_bin" json:"name"`
}

type NoteTag struct {
	NoteID int `gorm:"primaryKey;autoIncrement:false" json:"note_id"`
	TagID  int `gorm:"primaryKey;autoIncrement:false" json:"tag_id"`
}

type PublishRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	ImageIDs    []int  `json:"image_ids"`
}

type PublishResponse struct {
	ID int `json:"id"`
}
