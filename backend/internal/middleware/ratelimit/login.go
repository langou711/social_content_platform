package ratelimit

import (
	"context"
	"log"
	"net/http"
	"time"

	"backend/internal/cache"

	"github.com/gin-gonic/gin"
)

const (
	loginAttemptLimit = 10
	loginCountTimeout = 50 * time.Millisecond
)

// Login 在解析登录请求前按连接来源 IP 计数。
func Login(client *cache.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		ctx, cancel := context.WithTimeout(c.Request.Context(), loginCountTimeout)
		count, err := client.IncrementLoginAttempts(ctx, ip)
		cancel()
		if err != nil {
			log.Printf("count login attempts for IP %s: %v", ip, err)
			c.Next()
			return
		}
		if count > loginAttemptLimit {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"err": "too many login attempts"})
			return
		}
		c.Next()
	}
}
