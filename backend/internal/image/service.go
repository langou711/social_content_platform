package image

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
)

const (
	UploadRoot     = ".run/uploads"
	maxFileSize    = int64(10 << 20)
	fileInputError = "file must be a non-empty jpg, jpeg, png, or webp file no larger than 10 MiB"
)

var ErrInvalidFile = errors.New("invalid image file")

type ImageService struct {
	repo       *ImageRepo
	uploadRoot string
	copyFile   func(io.Writer, io.Reader) (int64, error)
	removeFile func(string) error
}

func NewImageService(repo *ImageRepo) *ImageService {
	return &ImageService{repo: repo, uploadRoot: UploadRoot, copyFile: io.Copy, removeFile: os.Remove}
}

func (s *ImageService) Upload(ctx context.Context, uploaderID int, header *multipart.FileHeader) (*Image, error) {
	if uploaderID <= 0 {
		return nil, errors.New("invalid uploader ID")
	}
	if err := validateFile(header); err != nil {
		return nil, err
	}

	filePath, imageURL, err := s.saveFile(uploaderID, header)
	if err != nil {
		return nil, fmt.Errorf("save image file: %w", err)
	}

	record := &Image{UploaderID: uploaderID, URL: imageURL}
	if err := s.repo.Create(ctx, record); err != nil {
		s.removeSavedFile(uploaderID, filePath)
		return nil, fmt.Errorf("insert image record: %w", err)
	}
	return record, nil
}

func validateFile(header *multipart.FileHeader) error {
	if header == nil || header.Size <= 0 || header.Size > maxFileSize {
		return ErrInvalidFile
	}
	switch strings.ToLower(filepath.Ext(header.Filename)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return nil
	default:
		return ErrInvalidFile
	}
}

func (s *ImageService) saveFile(uploaderID int, header *multipart.FileHeader) (string, string, error) {
	source, err := header.Open()
	if err != nil {
		return "", "", fmt.Errorf("open uploaded image: %w", err)
	}
	defer source.Close()

	directory := filepath.Join(s.uploadRoot, "images", strconv.Itoa(uploaderID))
	if err := os.MkdirAll(directory, 0755); err != nil {
		return "", "", fmt.Errorf("create image directory: %w", err)
	}
	destination, err := os.CreateTemp(directory, "image-*"+strings.ToLower(filepath.Ext(header.Filename)))
	if err != nil {
		return "", "", fmt.Errorf("create image file: %w", err)
	}
	filePath := destination.Name()

	copyFile := s.copyFile
	if copyFile == nil {
		copyFile = io.Copy
	}
	written, copyErr := copyFile(destination, io.LimitReader(source, maxFileSize+1))
	closeErr := destination.Close()
	if copyErr != nil {
		s.removeSavedFile(uploaderID, filePath)
		return "", "", fmt.Errorf("write image file: %w", copyErr)
	}
	if written <= 0 || written > maxFileSize || written != header.Size {
		s.removeSavedFile(uploaderID, filePath)
		return "", "", ErrInvalidFile
	}
	if closeErr != nil {
		s.removeSavedFile(uploaderID, filePath)
		return "", "", fmt.Errorf("close image file: %w", closeErr)
	}

	imageURL := fmt.Sprintf("/static/images/%d/%s", uploaderID, filepath.Base(filePath))
	return filePath, imageURL, nil
}

func (s *ImageService) removeSavedFile(uploaderID int, filePath string) {
	remove := s.removeFile
	if remove == nil {
		remove = os.Remove
	}
	if err := remove(filePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("remove failed image file for uploader %d at %s: %v", uploaderID, filePath, err)
	}
}
