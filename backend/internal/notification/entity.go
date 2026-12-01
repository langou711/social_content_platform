package notification

import "time"

// CommentOutbox 与评论同事务保存，按主键顺序投递。
type CommentOutbox struct {
	ID        uint64 `gorm:"primaryKey"`
	CommentID int    `gorm:"not null"`
}

type CommentNotification struct {
	ID          uint64    `gorm:"primaryKey"`
	CommentID   int       `gorm:"not null;uniqueIndex"`
	NoteID      int       `gorm:"not null"`
	SenderID    int       `gorm:"not null"`
	RecipientID int       `gorm:"not null"`
	CreatedAt   time.Time `gorm:"not null"`
}

// LikeOutbox 与新建点赞关系及计数同事务保存。
type LikeOutbox struct {
	ID       uint64 `gorm:"primaryKey"`
	NoteID   int    `gorm:"not null"`
	SenderID int    `gorm:"not null"`
}

type LikeNotification struct {
	ID          uint64    `gorm:"primaryKey"`
	NoteID      int       `gorm:"not null;uniqueIndex:idx_like_notification_note_sender"`
	SenderID    int       `gorm:"not null;uniqueIndex:idx_like_notification_note_sender"`
	RecipientID int       `gorm:"not null"`
	CreatedAt   time.Time `gorm:"not null"`
}

type ListItem struct {
	ID        uint64    `json:"id"`
	Type      string    `json:"type"`
	CommentID *int      `json:"comment_id,omitempty"`
	NoteID    int       `json:"note_id"`
	SenderID  int       `json:"sender_id"`
	CreatedAt time.Time `json:"created_at"`
}

type ListResponse struct {
	Notifications []ListItem `json:"notifications"`
}

type commentEvent struct {
	CommentID int `json:"comment_id"`
}

type likeEvent struct {
	NoteID   int `json:"note_id"`
	SenderID int `json:"sender_id"`
}
