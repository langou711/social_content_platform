package note

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *NoteHandler) Like(c *gin.Context) {
	h.handleLiked(c, func(ctx context.Context, userID, noteID int) (bool, error) {
		return true, h.noteService.Like(ctx, userID, noteID)
	})
}

func (h *NoteHandler) Unlike(c *gin.Context) {
	h.handleLiked(c, func(ctx context.Context, userID, noteID int) (bool, error) {
		return false, h.noteService.Unlike(ctx, userID, noteID)
	})
}

func (h *NoteHandler) IsLiked(c *gin.Context) {
	h.handleLiked(c, h.noteService.IsLiked)
}

func (h *NoteHandler) handleLiked(c *gin.Context, action func(context.Context, int, int) (bool, error)) {
	value, _ := c.Get("userID")
	userID, ok := value.(int)
	if !ok || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
		return
	}
	var request LikeRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidNoteID.Error()})
		return
	}
	liked, err := action(c.Request.Context(), userID, request.NoteID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidNoteID):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidNoteID.Error()})
		case errors.Is(err, ErrNoteNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrNoteNotFound.Error()})
		default:
			log.Printf("note like operation %s failed for note %d and user %d: %v", c.FullPath(), request.NoteID, userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, LikeResponse{Liked: liked})
}
