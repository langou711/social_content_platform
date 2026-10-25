package http

import (
	rediscache "backend/internal/cache"
	noteimage "backend/internal/image"
	"backend/internal/middleware/jwt"
	"backend/internal/user"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func SetRoutes(db *gorm.DB, cache *rediscache.Client) *gin.Engine {
	r := gin.Default()
	r.Static("/static", user.AvatarUploadRoot)
	userRepo := user.NewUserRepo(db)
	userService := user.NewUserService(userRepo, cache)
	userHandler := user.NewUserHandler(userService)
	videoRepo := noteimage.NewVideoRepo(db)
	videoService := noteimage.NewVideoService(videoRepo)
	videoHandler := noteimage.NewVideoHandler(videoService)
	userGroup := r.Group("/user")
	{
		userGroup.POST("/register", userHandler.CreateUser)
		userGroup.POST("/login", userHandler.Login)
		userGroup.POST("/refresh", userHandler.Refresh)
		userGroup.POST("/findByID", userHandler.FindByID)
		userGroup.POST("/findByUsername", userHandler.FindByUsername)
		userGroup.POST("/getProfile", userHandler.GetProfile)
		userGroup.POST("/changePassword", userHandler.ChangePassword)
	}
	protectedUserGroup := userGroup.Group("")
	protectedUserGroup.Use(jwt.JWTAuth(cache))
	{
		protectedUserGroup.POST("/logout", userHandler.Logout)
		protectedUserGroup.POST("/rename", userHandler.Rename)
		protectedUserGroup.POST("/uploadAvatar", userHandler.UploadAvatar)
		protectedUserGroup.POST("/updateProfile", userHandler.UpdateProfile)
	}
	protectedImageGroup := r.Group("/image")
	protectedImageGroup.Use(jwt.JWTAuth(cache))
	protectedImageGroup.POST("/upload", videoHandler.Upload)
	return r
}
