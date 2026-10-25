package user

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	userService *UserService
}

func NewUserHandler(userService *UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

func writeCreateUserError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidRegistrationInput):
		message := ErrInvalidRegistrationInput.Error()
		var inputErr *registrationInputError
		if errors.As(err, &inputErr) {
			message = inputErr.Error()
		}
		c.JSON(http.StatusBadRequest, gin.H{"err": message})
	case errors.Is(err, ErrUsernameTaken):
		c.JSON(http.StatusConflict, gin.H{"err": ErrUsernameTaken.Error()})
	default:
		log.Printf("create user failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
	}
}

// Login Handler 在 Service 返回错误时调用，再结束当前处理函数。
func writeLoginError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidLoginInput):
		c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidLoginInput.Error()})
	case errors.Is(err, ErrInvalidCredentials):
		c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidCredentials.Error()})
	case errors.Is(err, ErrSessionUnavailable):
		log.Printf("login session write failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"err": ErrSessionUnavailable.Error()})
	default:
		log.Printf("login failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
	}
}

func (h *UserHandler) FindByID(c *gin.Context) {
	var req FindByIDRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	user, err := h.userService.FindByID(c.Request.Context(), req.ID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidUserID):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidUserID.Error()})
		case errors.Is(err, ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrUserNotFound.Error()})
		default:
			log.Printf("find user by ID failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, FindByIDResponse{Username: user.Username})
}

func (h *UserHandler) GetProfile(c *gin.Context) {
	var req GetProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	user, err := h.userService.FindByID(c.Request.Context(), req.ID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidUserID):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidUserID.Error()})
		case errors.Is(err, ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrUserNotFound.Error()})
		default:
			log.Printf("get user profile failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, GetProfileResponse{
		ID:        user.ID,
		Username:  user.Username,
		AvatarURL: user.AvatarURL,
		Bio:       user.Bio,
	})
}

func (h *UserHandler) FindByUsername(c *gin.Context) {
	var req FindByUsernameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	user, err := h.userService.FindByUsername(c.Request.Context(), req.Username)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidUsername):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidUsername.Error()})
		case errors.Is(err, ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrUserNotFound.Error()})
		default:
			log.Printf("find user by username failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, FindByUsernameResponse{ID: user.ID})
}

func (h *UserHandler) ChangePassword(c *gin.Context) {
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	err := h.userService.ChangePassword(c.Request.Context(), req.Username, req.OldPassword, req.NewPassword, req.ConfirmNewPassword)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidUsername):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidUsername.Error()})
		case errors.Is(err, ErrInvalidPasswordChange):
			c.JSON(http.StatusBadRequest, gin.H{"err": err.Error()})
		case errors.Is(err, ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrUserNotFound.Error()})
		case errors.Is(err, ErrInvalidCredentials):
			c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidCredentials.Error()})
		case errors.Is(err, ErrSessionUnavailable):
			log.Printf("password change session cleanup failed: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"err": ErrSessionUnavailable.Error()})
		default:
			log.Printf("password change failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "password changed; please log in again"})
}

func (h *UserHandler) Rename(c *gin.Context) {
	value, exists := c.Get("userID")
	userID, ok := value.(int)
	tokenValue, tokenExists := c.Get("accessToken")
	oldToken, tokenOK := tokenValue.(string)
	if !exists || !ok || userID <= 0 || !tokenExists || !tokenOK || oldToken == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidSession.Error()})
		return
	}
	var req RenameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	token, err := h.userService.Rename(c.Request.Context(), userID, req.NewUsername, oldToken)
	if err != nil {
		status, message := http.StatusInternalServerError, "internal server error"
		switch {
		case errors.Is(err, ErrInvalidSession):
			status, message = http.StatusUnauthorized, ErrInvalidSession.Error()
		case errors.Is(err, ErrInvalidUsername):
			status, message = http.StatusBadRequest, ErrInvalidUsername.Error()
		case errors.Is(err, ErrUserNotFound):
			status, message = http.StatusNotFound, ErrUserNotFound.Error()
		case errors.Is(err, ErrUsernameTaken):
			status, message = http.StatusConflict, ErrUsernameTaken.Error()
		case errors.Is(err, ErrSessionUnavailable):
			status, message = http.StatusServiceUnavailable, ErrSessionUnavailable.Error()
		}
		if status >= 500 {
			log.Printf("rename failed for user %d: %v", userID, err)
		}
		body := gin.H{"err": message}
		var completed *renameCompletedError
		if errors.As(err, &completed) {
			body["username_updated"] = true
			body["err"] = "username updated, but " + message + "; refresh or log in again"
		}
		c.JSON(status, body)
		return
	}
	c.JSON(http.StatusOK, RenameResponse{AccessToken: token})
}

func (h *UserHandler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	accessToken, err := h.userService.RefreshAccessToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidRefreshInput):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidRefreshInput.Error()})
		case errors.Is(err, ErrInvalidRefreshToken):
			c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidRefreshToken.Error()})
		case errors.Is(err, ErrSessionUnavailable):
			log.Printf("refresh session failed: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"err": ErrSessionUnavailable.Error()})
		default:
			log.Printf("refresh failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, RefreshResponse{AccessToken: accessToken})
}

func (h *UserHandler) CreateUser(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"err": "invalid request body",
		})
		return
	}
	user := &User{
		Username: req.Username,
		Password: req.Password,
	}
	if err := h.userService.CreateUser(user, c.Request.Context()); err != nil {
		writeCreateUserError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
	})
}

func (h *UserHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"err": "invalid request body",
		})
		return
	}
	accessToken, refreshToken, err := h.userService.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		writeLoginError(c, err)
		return
	}
	res := &LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}
	c.JSON(http.StatusOK, res)
}

func (h *UserHandler) Logout(c *gin.Context) {
	value, exists := c.Get("userID")
	userID, ok := value.(int)
	if !exists || !ok || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidSession.Error()})
		return
	}
	if err := h.userService.Logout(c.Request.Context(), userID); err != nil {
		log.Printf("logout failed for user %d: %v", userID, err)
		switch {
		case errors.Is(err, ErrSessionUnavailable):
			c.JSON(http.StatusServiceUnavailable, gin.H{"err": ErrSessionUnavailable.Error()})
		case errors.Is(err, ErrInvalidSession):
			c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidSession.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

func (h *UserHandler) UploadAvatar(c *gin.Context) {
	value, exists := c.Get("userID")
	userID, ok := value.(int)
	if !exists || !ok || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidSession.Error()})
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": avatarFileInputMessage})
		return
	}

	avatarURL, err := h.userService.UpdateAvatar(c.Request.Context(), userID, file)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAvatarFile):
			c.JSON(http.StatusBadRequest, gin.H{"err": avatarFileInputMessage})
		case errors.Is(err, ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrUserNotFound.Error()})
		default:
			log.Printf("avatar upload failed for user %d: %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, AvatarResponse{AvatarURL: avatarURL})
}

func (h *UserHandler) UpdateProfile(c *gin.Context) {
	value, exists := c.Get("userID")
	userID, ok := value.(int)
	if !exists || !ok || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"err": ErrInvalidSession.Error()})
		return
	}

	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"err": "invalid request body"})
		return
	}
	if err := h.userService.UpdateProfile(c.Request.Context(), userID, req.Bio); err != nil {
		switch {
		case errors.Is(err, ErrInvalidBio):
			c.JSON(http.StatusBadRequest, gin.H{"err": ErrInvalidBio.Error()})
		case errors.Is(err, ErrUserNotFound):
			c.JSON(http.StatusNotFound, gin.H{"err": ErrUserNotFound.Error()})
		default:
			log.Printf("update profile failed for user %d: %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"err": "internal server error"})
		}
		return
	}
	c.JSON(http.StatusOK, UpdateProfileResponse{Message: "profile updated"})
}
