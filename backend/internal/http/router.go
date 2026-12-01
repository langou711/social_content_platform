package http

import (
	rediscache "backend/internal/cache"
	"backend/internal/comment"
	"backend/internal/feed"
	noteimage "backend/internal/image"
	"backend/internal/middleware/jwt"
	"backend/internal/middleware/ratelimit"
	"backend/internal/note"
	"backend/internal/notification"
	"backend/internal/user"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func SetRoutes(db *gorm.DB, cache *rediscache.Client) *gin.Engine {
	r := gin.Default()
	// 当前服务直连，以连接来源地址为准。
	_ = r.SetTrustedProxies(nil)
	r.Static("/static", user.AvatarUploadRoot)
	userRepo := user.NewUserRepo(db)
	userService := user.NewUserService(userRepo, cache)
	userHandler := user.NewUserHandler(userService)
	imageRepo := noteimage.NewImageRepo(db)
	imageService := noteimage.NewImageService(imageRepo)
	imageHandler := noteimage.NewImageHandler(imageService)
	noteRepo := note.NewNoteRepo(db)
	noteService := note.NewNoteService(noteRepo, cache)
	noteHandler := note.NewNoteHandler(noteService)
	commentHandler := comment.NewCommentHandler(comment.NewCommentService(comment.NewCommentRepo(db)))
	notificationHandler := notification.NewNotificationHandler(notification.NewNotificationService(notification.NewNotificationRepo(db)))
	feedRepo := feed.NewFeedRepo(db)
	feedService := feed.NewFeedService(feedRepo, cache)
	feedHandler := feed.NewFeedHandler(feedService)
	userGroup := r.Group("/user")
	{
		userGroup.POST("/register", userHandler.CreateUser)
		userGroup.POST("/login", ratelimit.Login(cache), userHandler.Login)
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
	{
		protectedImageGroup.POST("/upload", imageHandler.Upload)
	}
	commentGroup := r.Group("/comment")
	{
		commentGroup.POST("/listAll", commentHandler.ListAll)
	}
	protectedCommentGroup := commentGroup.Group("")
	protectedCommentGroup.Use(jwt.JWTAuth(cache))
	{
		protectedCommentGroup.POST("/publish", commentHandler.Publish)
		protectedCommentGroup.POST("/delete", commentHandler.Delete)
	}
	protectedNotificationGroup := r.Group("/notification")
	protectedNotificationGroup.Use(jwt.JWTAuth(cache))
	{
		protectedNotificationGroup.POST("/list", notificationHandler.List)
	}
	noteGroup := r.Group("/note")
	{
		noteGroup.POST("/getDetail", noteHandler.GetDetail)
		noteGroup.POST("/listLatest", feedHandler.ListLatest)
	}
	protectedNoteGroup := r.Group("/note")
	protectedNoteGroup.Use(jwt.JWTAuth(cache))
	{
		protectedNoteGroup.POST("/publish", noteHandler.Publish)
		protectedNoteGroup.POST("/delete", noteHandler.Delete(feedService.ForgetNote))
		protectedNoteGroup.POST("/like", noteHandler.Like)
		protectedNoteGroup.POST("/unlike", noteHandler.Unlike)
		protectedNoteGroup.POST("/isLiked", noteHandler.IsLiked)
	}
	return r
}
