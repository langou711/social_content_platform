package feed

import "time"

type ListLatestRequest struct {
	Limit int `json:"limit"`
	// LatestTime 是毫秒时间戳；0 表示第一页。
	LatestTime int64 `json:"latest_time"`
}

type ListAuthor struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

type ListNote struct {
	ID        int        `json:"id"`
	Title     string     `json:"title"`
	CoverURL  string     `json:"cover_url"`
	CreatedAt time.Time  `json:"created_at"`
	Author    ListAuthor `json:"author"`
}

type ListLatestResponse struct {
	NoteList []ListNote `json:"note_list"`
	// NextTime 取本页最后一条的创建时间，供下一页使用。
	NextTime int64 `json:"next_time"`
	// HasMore 仅根据本页是否达到 limit 推测，不保证下一页有数据。
	HasMore bool `json:"has_more"`
}
