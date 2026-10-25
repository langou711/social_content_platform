package image

// Image records the owner and public URL of an uploaded image.
type Image struct {
	ID         int    `gorm:"primaryKey" json:"id"`
	UploaderID int    `gorm:"column:uploader_id;not null;index" json:"uploader_id"`
	URL        string `gorm:"column:url;not null" json:"url"`
}

type UploadResponse struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}
