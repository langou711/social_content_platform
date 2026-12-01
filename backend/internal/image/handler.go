package image

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

type ImageHandler struct {
	service *ImageService
}

func NewImageHandler(service *ImageService) *ImageHandler {
	return &ImageHandler{service: service}
}

func (h *ImageHandler) Upload(c *gin.Context) {
	value, exists := c.Get("userID")
	uploaderID, ok := value.(int)
	if !exists || !ok || uploaderID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": fileInputError})
		return
	}
	if c.Request.MultipartForm == nil || len(c.Request.MultipartForm.File["file"]) != 1 {
		c.JSON(http.StatusBadRequest, gin.H{"err": fileInputError})
		return
	}
	for field, files := range c.Request.MultipartForm.File {
		if field != "file" && len(files) > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"err": fileInputError})
			return
		}
	}

	record, err := h.service.Upload(c.Request.Context(), uploaderID, file)
	if err != nil {
		if errors.Is(err, ErrInvalidFile) {
			c.JSON(http.StatusBadRequest, gin.H{"err": fileInputError})
			return
		}
		log.Printf("image upload failed for uploader %d: %v", uploaderID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, UploadResponse{ID: record.ID, URL: record.URL})
}
