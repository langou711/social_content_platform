package comment

import "time"

type Comment struct {
	ID        int       `gorm:"primaryKey"`
	NoteID    int       `gorm:"not null;index"`
	AuthorID  int       `gorm:"not null"`
	Content   string    `gorm:"type:longtext;not null"`
	CreatedAt time.Time `gorm:"not null;autoCreateTime"`
}

type PublishRequest struct {
	NoteID  int    `json:"note_id"`
	Content string `json:"content"`
}

type PublishResponse struct {
	ID int `json:"id"`
}

type ListAllRequest struct {
	NoteID int `json:"note_id"`
}

type ListItem struct {
	ID        int       `json:"id"`
	AuthorID  int       `json:"author_id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type DeleteRequest struct {
	CommentID int `json:"comment_id"`
}

type DeleteResponse struct {
	Deleted bool `json:"deleted"`
}
