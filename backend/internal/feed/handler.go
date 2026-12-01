package feed

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

type FeedHandler struct{ service *FeedService }

func NewFeedHandler(service *FeedService) *FeedHandler { return &FeedHandler{service: service} }

// ListLatest 负责绑定请求和转换 HTTP 响应，具体查询由 Service 处理。
func (h *FeedHandler) ListLatest(c *gin.Context) {
	var req ListLatestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": errInvalidList.Error()})
		return
	}
	result, err := h.service.ListLatest(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, errInvalidList) {
			c.JSON(http.StatusBadRequest, gin.H{"err": errInvalidList.Error()})
			return
		}
		log.Printf("list latest notes failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, result)
}
