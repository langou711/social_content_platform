package user

import (
	"backend/internal/auth"
	rediscache "backend/internal/cache"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrInvalidRegistrationInput = errors.New("invalid registration input")
	ErrInvalidLoginInput        = errors.New("username and password are required")
	ErrInvalidCredentials       = errors.New("username or password is incorrect")
	ErrSessionUnavailable       = errors.New("session service unavailable")
	ErrInvalidSession           = errors.New("invalid session")
	ErrInvalidRefreshInput      = errors.New("refresh token is required")
	ErrInvalidRefreshToken      = errors.New("invalid refresh token")
	ErrInvalidUserID            = errors.New("user ID must be positive")
	ErrUserNotFound             = errors.New("user not found")
	ErrInvalidUsername          = errors.New("username must be non-blank and at most 30 bytes")
	ErrInvalidPasswordChange    = errors.New("invalid password change input")
	ErrInvalidAvatarFile        = errors.New("invalid avatar file")
	ErrInvalidBio               = errors.New("bio must be non-blank and at most 90 bytes")
)

const credentialTransactionTimeout = 5 * time.Second

// 只有数据库改名已确认提交后，才用此错误标记后续令牌阶段失败。
type renameCompletedError struct {
	cause error
}

func (e *renameCompletedError) Error() string { return "username updated: " + e.cause.Error() }
func (e *renameCompletedError) Unwrap() error { return e.cause }

// 保留具体校验提示，同时支持errors.Is识别参数错误这一类别。
type registrationInputError struct {
	message string
}

func (e *registrationInputError) Error() string { return e.message }
func (e *registrationInputError) Unwrap() error { return ErrInvalidRegistrationInput }

type UserService struct {
	userRepo         *UserRepo
	cache            *rediscache.Client
	avatarUploadRoot string
}

func NewUserService(userRepo *UserRepo, cache *rediscache.Client) *UserService {
	return &UserService{
		userRepo:         userRepo,
		cache:            cache,
		avatarUploadRoot: AvatarUploadRoot,
	}
}

func (us *UserService) FindByID(ctx context.Context, userID int) (*User, error) {
	if userID <= 0 {
		return nil, ErrInvalidUserID
	}
	user, err := us.userRepo.FindByID(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: %w", ErrUserNotFound, err)
	}
	if err != nil {
		return nil, fmt.Errorf("find user by ID: %w", err)
	}
	return user, nil
}

func (us *UserService) UpdateProfile(ctx context.Context, userID int, bio string) error {
	if userID <= 0 {
		return ErrInvalidSession
	}
	bio = strings.TrimSpace(bio)
	if bio == "" || len(bio) > 90 {
		return ErrInvalidBio
	}
	if err := us.userRepo.UpdateBio(ctx, userID, bio); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: %w", ErrUserNotFound, err)
		}
		return fmt.Errorf("update profile bio: %w", err)
	}
	return nil
}

func (us *UserService) FindByUsername(ctx context.Context, username string) (*User, error) {
	if strings.TrimSpace(username) == "" || len(username) > 30 {
		return nil, ErrInvalidUsername
	}
	user, err := us.userRepo.FindByUsername(username, ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: %w", ErrUserNotFound, err)
	}
	if err != nil {
		return nil, fmt.Errorf("find user by username: %w", err)
	}
	return user, nil
}

func (us *UserService) CreateUser(user *User, ctx context.Context) error {
	if user == nil {
		return &registrationInputError{message: "user is required"}
	}
	if strings.TrimSpace(user.Username) == "" {
		return &registrationInputError{message: "username is required"}
	}
	if len(user.Username) > 30 {
		return &registrationInputError{message: "username too long"}
	}
	if err := validatePassword(user.Password); err != nil {
		return &registrationInputError{message: err.Error()}
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	user.Password = string(passwordHash)
	if err := us.userRepo.CreateUser(user, ctx); err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

// 注册和改密共用密码规则，不在此处进行哈希或数据库操作。
func validatePassword(password string) error {
	if password == "" {
		return errors.New("password is required")
	}
	if len(password) > 20 {
		return errors.New("password too long")
	}
	var hasLower, hasUpper, hasDigit bool
	for _, v := range password {
		switch {
		case v >= 'a' && v <= 'z':
			hasLower = true
		case v >= 'A' && v <= 'Z':
			hasUpper = true
		case v >= '0' && v <= '9':
			hasDigit = true
		default:
			return errors.New("password can only contain ASCII letters and digits")
		}
	}
	if !hasLower || !hasUpper || !hasDigit {
		return errors.New("password must contain uppercase letters, lowercase letters and digits")
	}
	return nil
}

func (us *UserService) Login(ctx context.Context, username, password string) (string, string, error) {
	if strings.TrimSpace(username) == "" || password == "" {
		return "", "", ErrInvalidLoginInput
	}
	txCtx, cancel := context.WithTimeout(ctx, credentialTransactionTimeout)
	defer cancel()
	var accessToken, refreshToken string
	err := us.userRepo.WithTransaction(txCtx, func(txRepo *UserRepo) error {
		user, err := txRepo.FindByUsernameForUpdate(txCtx, username)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidCredentials
		}
		if err != nil {
			return fmt.Errorf("find user for login: %w", err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
			if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				return ErrInvalidCredentials
			}
			return fmt.Errorf("verify login password: %w", err)
		}
		accessToken, err = auth.GenerateToken(user.ID, user.Username)
		if err != nil {
			return fmt.Errorf("generate token: %w", err)
		}
		refreshToken, err = auth.GenerateRefreshToken()
		if err != nil {
			return fmt.Errorf("generate refresh token: %w", err)
		}
		cacheCtx, cancelCache := context.WithTimeout(txCtx, 50*time.Millisecond)
		defer cancelCache()
		if err := us.cache.ReplaceSession(cacheCtx, user.ID, accessToken, refreshToken,
			15*time.Minute, 7*24*time.Hour,
		); err != nil {
			return fmt.Errorf("%w: %w", ErrSessionUnavailable, err)
		}
		return nil
	})
	if err != nil {
		// 包括事务提交失败；未确认整个流程成功时，不向前端返回令牌。
		return "", "", err
	}
	return accessToken, refreshToken, nil
}

func (us *UserService) ChangePassword(ctx context.Context, username, oldPassword, newPassword, confirmNewPassword string) error {
	if strings.TrimSpace(username) == "" || len(username) > 30 {
		return ErrInvalidUsername
	}
	if oldPassword == "" {
		return fmt.Errorf("%w: old password is required", ErrInvalidPasswordChange)
	}
	if err := validatePassword(newPassword); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidPasswordChange, err.Error())
	}
	if newPassword != confirmNewPassword {
		return fmt.Errorf("%w: new passwords do not match", ErrInvalidPasswordChange)
	}
	txCtx, cancel := context.WithTimeout(ctx, credentialTransactionTimeout)
	defer cancel()
	return us.userRepo.WithTransaction(txCtx, func(txRepo *UserRepo) error {
		user, err := txRepo.FindByUsernameForUpdate(txCtx, username)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		if err != nil {
			return fmt.Errorf("find user for password change: %w", err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(oldPassword)); err != nil {
			if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				return ErrInvalidCredentials
			}
			return fmt.Errorf("verify old password: %w", err)
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash new password: %w", err)
		}
		if err := us.Logout(txCtx, user.ID); err != nil {
			return err
		}
		if err := txRepo.ChangePassword(txCtx, user.ID, string(passwordHash)); err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		return nil
	})
}

func (us *UserService) Rename(ctx context.Context, userID int, newUsername, oldAccessToken string) (string, error) {
	if userID <= 0 || oldAccessToken == "" {
		return "", ErrInvalidSession
	}
	if strings.TrimSpace(newUsername) == "" || len(newUsername) > 30 {
		return "", ErrInvalidUsername
	}
	dbCtx, cancelDB := context.WithTimeout(ctx, credentialTransactionTimeout)
	err := us.userRepo.Rename(dbCtx, userID, newUsername)
	cancelDB()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("%w: %w", ErrUserNotFound, err)
	}
	if err != nil {
		return "", fmt.Errorf("rename user: %w", err)
	}
	// Rename已提交；之后任何失败都保留数据库结果，并明确通知调用方。
	accessToken, err := auth.GenerateToken(userID, newUsername)
	if err != nil {
		return "", &renameCompletedError{cause: fmt.Errorf("generate rename token: %w", err)}
	}
	cacheCtx, cancelCache := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancelCache()
	err = us.cache.ReplaceAccessToken(cacheCtx, userID, oldAccessToken, accessToken, 15*time.Minute)
	if errors.Is(err, rediscache.ErrAccessSessionInvalid) {
		return "", &renameCompletedError{cause: ErrInvalidSession}
	}
	if err != nil {
		return "", &renameCompletedError{cause: fmt.Errorf("%w: replace rename access token: %w", ErrSessionUnavailable, err)}
	}
	return accessToken, nil
}

func (us *UserService) RefreshAccessToken(ctx context.Context, refreshToken string) (string, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return "", ErrInvalidRefreshInput
	}
	readCtx, cancelRead := context.WithTimeout(ctx, 50*time.Millisecond)
	ownerID, err := us.cache.GetBytes(readCtx, us.cache.Key("refresh:%s", refreshToken))
	if err != nil {
		cancelRead()
		if errors.Is(err, redis.Nil) {
			return "", ErrInvalidRefreshToken
		}
		return "", fmt.Errorf("%w: read refresh index: %w", ErrSessionUnavailable, err)
	}
	userID, err := strconv.Atoi(string(ownerID))
	if err != nil || userID <= 0 {
		cancelRead()
		return "", ErrInvalidRefreshToken
	}
	currentRefresh, err := us.cache.GetBytes(readCtx, us.cache.Key("user:%d:refresh", userID))
	cancelRead()
	if errors.Is(err, redis.Nil) {
		return "", ErrInvalidRefreshToken
	}
	if err != nil {
		return "", fmt.Errorf("%w: read refresh session: %w", ErrSessionUnavailable, err)
	}
	if string(currentRefresh) != refreshToken {
		return "", ErrInvalidRefreshToken
	}
	// MySQL只提供账号资料，不读取或写入会话令牌。
	user, err := us.userRepo.FindByID(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrInvalidRefreshToken
	}
	if err != nil {
		return "", fmt.Errorf("find user for refresh: %w", err)
	}
	accessToken, err := auth.GenerateToken(user.ID, user.Username)
	if err != nil {
		return "", fmt.Errorf("generate refresh access token: %w", err)
	}
	// 数据库查询使用原请求上下文；Redis提交单独获得50ms预算。
	writeCtx, cancelWrite := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancelWrite()
	err = us.cache.RefreshAccessToken(writeCtx, userID, refreshToken, accessToken, 15*time.Minute)
	if errors.Is(err, rediscache.ErrRefreshSessionInvalid) {
		return "", ErrInvalidRefreshToken
	}
	if err != nil {
		return "", fmt.Errorf("%w: update access session: %w", ErrSessionUnavailable, err)
	}
	return accessToken, nil
}

func (us *UserService) Logout(ctx context.Context, userID int) error {
	if userID <= 0 {
		return ErrInvalidSession
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()

	keys := []string{
		us.cache.Key("user:%d", userID),
		us.cache.Key("user:%d:refresh", userID),
	}
	refreshToken, err := us.cache.GetBytes(cacheCtx, keys[1])
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("%w: read refresh session: %w", ErrSessionUnavailable, err)
	}
	if len(refreshToken) > 0 {
		keys = append(keys, us.cache.Key("refresh:%s", string(refreshToken)))
	}
	if err := us.cache.Del(cacheCtx, keys...); err != nil {
		return fmt.Errorf("%w: delete session: %w", ErrSessionUnavailable, err)
	}
	return nil
}
