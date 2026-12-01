package notification

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

type NotificationHandler struct {
	service *NotificationService
}

func NewNotificationHandler(service *NotificationService) *NotificationHandler {
	return &NotificationHandler{service: service}
}

func (h *NotificationHandler) List(c *gin.Context) {
	value, _ := c.Get("userID")
	userID, ok := value.(int)
	if !ok || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": "invalid session"})
		return
	}
	response, err := h.service.List(c.Request.Context(), userID)
	if err != nil {
		log.Printf("list notifications for user %d failed: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, response)
}
