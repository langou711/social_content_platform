package comment

import (
	"errors"
	"log"
	"net/http"

	"backend/internal/note"

	"github.com/gin-gonic/gin"
)

type CommentHandler struct {
	service *CommentService
}

func NewCommentHandler(service *CommentService) *CommentHandler {
	return &CommentHandler{service: service}
}

func (h *CommentHandler) Publish(c *gin.Context) {
	value, _ := c.Get("userID")
	authorID, ok := value.(int)
	if !ok || authorID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
		return
	}
	var request PublishRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": errInvalidComment.Error()})
		return
	}
	id, err := h.service.Publish(c.Request.Context(), authorID, request)
	if err != nil {
		switch {
		case errors.Is(err, errInvalidComment):
			c.JSON(http.StatusBadRequest, gin.H{"err": errInvalidComment.Error()})
		case errors.Is(err, note.ErrNoteNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": note.ErrNoteNotFound.Error()})
		default:
			log.Printf("publish comment on note %d failed for user %d: %v", request.NoteID, authorID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, PublishResponse{ID: id})
}

func (h *CommentHandler) ListAll(c *gin.Context) {
	var request ListAllRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": note.ErrInvalidNoteID.Error()})
		return
	}
	items, err := h.service.ListAll(c.Request.Context(), request.NoteID)
	if err != nil {
		switch {
		case errors.Is(err, note.ErrInvalidNoteID):
			c.JSON(http.StatusBadRequest, gin.H{"err": note.ErrInvalidNoteID.Error()})
		case errors.Is(err, note.ErrNoteNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": note.ErrNoteNotFound.Error()})
		default:
			log.Printf("list comments on note %d failed: %v", request.NoteID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *CommentHandler) Delete(c *gin.Context) {
	value, _ := c.Get("userID")
	authorID, ok := value.(int)
	if !ok || authorID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
		return
	}
	var request DeleteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": errInvalidCommentID.Error()})
		return
	}
	if err := h.service.Delete(c.Request.Context(), authorID, request.CommentID); err != nil {
		switch {
		case errors.Is(err, errInvalidCommentID):
			c.JSON(http.StatusBadRequest, gin.H{"err": errInvalidCommentID.Error()})
		case errors.Is(err, errCommentNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": errCommentNotFound.Error()})
		default:
			log.Printf("delete comment %d failed for user %d: %v", request.CommentID, authorID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, DeleteResponse{Deleted: true})
}
