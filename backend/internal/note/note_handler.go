package note

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

type NoteHandler struct {
	noteService *NoteService
}

func NewNoteHandler(noteService *NoteService) *NoteHandler {
	return &NoteHandler{noteService: noteService}
}

func (h *NoteHandler) Publish(c *gin.Context) {
	value, exists := c.Get("userID")
	authorID, ok := value.(int)
	if !exists || !ok || authorID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
		return
	}

	var request PublishRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidPublish.Error()})
		return
	}
	id, err := h.noteService.Publish(c.Request.Context(), authorID, request)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidPublish):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidPublish.Error()})
		case errors.Is(err, ErrImageNotOwned):
			c.JSON(http.StatusForbidden, gin.H{"err": ErrImageNotOwned.Error()})
		case errors.Is(err, ErrImageNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrImageNotFound.Error()})
		default:
			log.Printf("publish note failed for user %d: %v", authorID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, PublishResponse{ID: id})
}

func (h *NoteHandler) GetDetail(c *gin.Context) {
	var request GetDetailRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidNoteID.Error()})
		return
	}
	detail, err := h.noteService.GetDetail(c.Request.Context(), request.ID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidNoteID):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidNoteID.Error()})
		case errors.Is(err, ErrNoteNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrNoteNotFound.Error()})
		default:
			log.Printf("get note detail for note %d failed: %v", request.ID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *NoteHandler) Delete(forgetLocal func(int)) gin.HandlerFunc {
	return func(c *gin.Context) {
		value, _ := c.Get("userID")
		authorID, ok := value.(int)
		if !ok || authorID <= 0 {
			c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
			return
		}
		var request DeleteRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidNoteID.Error()})
			return
		}
		if err := h.noteService.delete(c.Request.Context(), authorID, request.NoteID, forgetLocal); err != nil {
			switch {
			case errors.Is(err, ErrInvalidNoteID):
				c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidNoteID.Error()})
			case errors.Is(err, ErrNoteNotFound):
				c.JSON(http.StatusNotFound, gin.H{"err": ErrNoteNotFound.Error()})
			default:
				log.Printf("delete note %d failed for user %d: %v", request.NoteID, authorID, err)
				c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
			}
			return
		}
		c.JSON(http.StatusOK, DeleteResponse{Deleted: true})
	}
}
