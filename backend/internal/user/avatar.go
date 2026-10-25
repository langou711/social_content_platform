package user

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

const (
	AvatarUploadRoot             = ".run/uploads"
	maxAvatarFileSize      int64 = 10 << 20
	avatarFileInputMessage       = "file must be a non-empty jpg, jpeg, png, or webp file no larger than 10 MiB"
)

func (us *UserService) UpdateAvatar(ctx context.Context, userID int, file *multipart.FileHeader) (string, error) {
	if userID <= 0 {
		return "", ErrInvalidSession
	}
	if err := validateAvatarFile(file); err != nil {
		return "", err
	}

	filePath, avatarURL, err := us.saveAvatarFile(userID, file)
	if err != nil {
		return "", fmt.Errorf("save avatar file: %w", err)
	}
	if err := us.userRepo.UpdateAvatarURL(ctx, userID, avatarURL); err != nil {
		us.removeAvatarFile(userID, filePath)
		if errors.Is(err, ErrUserNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("%w: %w", ErrUserNotFound, err)
		}
		return "", fmt.Errorf("update avatar URL: %w", err)
	}
	return avatarURL, nil
}

func validateAvatarFile(file *multipart.FileHeader) error {
	if file == nil || file.Size <= 0 || file.Size > maxAvatarFileSize {
		return ErrInvalidAvatarFile
	}
	switch strings.ToLower(filepath.Ext(file.Filename)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return nil
	default:
		return ErrInvalidAvatarFile
	}
}

func (us *UserService) saveAvatarFile(userID int, header *multipart.FileHeader) (string, string, error) {
	source, err := header.Open()
	if err != nil {
		return "", "", fmt.Errorf("open uploaded avatar: %w", err)
	}
	defer source.Close()

	directory := filepath.Join(us.avatarUploadRoot, "avatars", strconv.Itoa(userID))
	if err := os.MkdirAll(directory, 0755); err != nil {
		return "", "", fmt.Errorf("create avatar directory: %w", err)
	}
	destination, err := os.CreateTemp(directory, "avatar-*"+strings.ToLower(filepath.Ext(header.Filename)))
	if err != nil {
		return "", "", fmt.Errorf("create avatar file: %w", err)
	}
	filePath := destination.Name()

	written, copyErr := io.Copy(destination, io.LimitReader(source, maxAvatarFileSize+1))
	closeErr := destination.Close()
	if copyErr != nil {
		us.removeAvatarFile(userID, filePath)
		return "", "", fmt.Errorf("write avatar file: %w", copyErr)
	}
	if written <= 0 || written > maxAvatarFileSize || written != header.Size {
		us.removeAvatarFile(userID, filePath)
		return "", "", ErrInvalidAvatarFile
	}
	if closeErr != nil {
		us.removeAvatarFile(userID, filePath)
		return "", "", fmt.Errorf("close avatar file: %w", closeErr)
	}

	avatarURL := fmt.Sprintf("/static/avatars/%d/%s", userID, filepath.Base(filePath))
	return filePath, avatarURL, nil
}

func (us *UserService) removeAvatarFile(userID int, filePath string) {
	if err := os.Remove(filePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("remove failed avatar file for user %d at %s: %v", userID, filePath, err)
	}
}
