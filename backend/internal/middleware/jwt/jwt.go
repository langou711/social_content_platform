package jwt

import (
	"backend/internal/auth"
	rediscache "backend/internal/cache"
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// JWTAuth 验证JWT，并仅以Redis中的当前会话为准。
func JWTAuth(cache *rediscache.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"err": "missing authorization header",
			})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"err": "invalid authorization header",
			})
			return
		}

		tokenString := parts[1]
		if tokenString == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"err": "invalid authorization header",
			})
			return
		}

		claims, err := auth.ParseToken(tokenString)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"err": "invalid or expired token",
			})
			return
		}

		check(c, claims, tokenString, cache)
	}
}

func check(c *gin.Context, claims *auth.Claims, tokenString string, cache *rediscache.Client) {
	if claims.UserID <= 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"err": "invalid token user"})
		return
	}

	key := cache.Key("user:%d", claims.UserID)
	cacheCtx, cancel := context.WithTimeout(c.Request.Context(), 50*time.Millisecond)
	b, err := cache.GetBytes(cacheCtx, key)
	cancel()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"err": "token has been revoked"})
			return
		}
		log.Printf("read session for user %d: %v", claims.UserID, err)
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"err": "session service unavailable"})
		return
	}
	if string(b) != tokenString {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"err": "token has been revoked"})
		return
	}

	c.Set("userID", claims.UserID)
	c.Set("username", claims.Username)
	c.Set("accessToken", tokenString)
	c.Next()
}
