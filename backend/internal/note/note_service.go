package note

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	rediscache "backend/internal/cache"
	noteimage "backend/internal/image"
	"backend/internal/timeline"
	"github.com/redis/go-redis/v9"
)

var (
	ErrInvalidPublish     = errors.New("invalid publish request")
	ErrImageNotFound      = errors.New("image not found")
	ErrImageNotOwned      = errors.New("image does not belong to current user")
	ErrInvalidNoteID      = errors.New("invalid note id")
	ErrNoteNotFound       = errors.New("note not found")
	ErrInvalidNoteData    = errors.New("incomplete note detail data")
	errDetailCacheMiss    = errors.New("note detail cache miss")
	errInvalidDetailCache = errors.New("invalid note detail cache entry")
)

const (
	maxTitleBytes       = 60
	maxDescriptionRunes = 1000
	minImages           = 1
	maxImages           = 9
	maxTags             = 5
	maxTagRunes         = 20
	detailCacheTTL      = 5 * time.Minute
	detailLockTTL       = 2 * time.Second
	detailRedisTimeout  = 50 * time.Millisecond
	detailPollInterval  = 20 * time.Millisecond
	detailMaxPolls      = 5
)

var tagPattern = regexp.MustCompile(`#([\p{L}\p{N}_]+)`)

type NoteService struct {
	noteRepo *NoteRepo
	cache    *rediscache.Client
}

func NewNoteService(noteRepo *NoteRepo, cache *rediscache.Client) *NoteService {
	return &NoteService{noteRepo: noteRepo, cache: cache}
}

func (s *NoteService) delete(ctx context.Context, authorID, noteID int, forgetLocal func(int)) error {
	if noteID <= 0 {
		return ErrInvalidNoteID
	}
	affected, err := s.noteRepo.softDeleteOwned(ctx, noteID, authorID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNoteNotFound
	}
	if affected != 1 {
		return fmt.Errorf("soft deleting note %d affected %d rows", noteID, affected)
	}
	// MySQL 已提交。请求即使取消，也给每次缓存失效留出有限时间。
	if forgetLocal != nil {
		forgetLocal(noteID)
	}
	if s.cache != nil {
		s.invalidateDeletedNote(context.WithoutCancel(ctx), noteID)
	}
	return nil
}

func (s *NoteService) invalidateDeletedNote(ctx context.Context, noteID int) {
	removeCtx, cancel := context.WithTimeout(ctx, detailRedisTimeout)
	err := s.cache.Del(removeCtx, s.cache.NoteDetailKey(noteID), s.cache.NoteListEntityKey(noteID))
	cancel()
	if err != nil {
		log.Printf("invalidate deleted note %d entity caches: %v", noteID, err)
	}
	removeCtx, cancel = context.WithTimeout(ctx, detailRedisTimeout)
	defer cancel()
	if err := s.cache.RemoveTimelineNote(removeCtx, noteID); err != nil {
		log.Printf("remove deleted note %d from timeline: %v", noteID, err)
	}
}

type preparedPublish struct {
	title       string
	description string
	imageIDs    []int
	tags        []string
}

func preparePublish(request PublishRequest) (preparedPublish, error) {
	title := strings.TrimSpace(request.Title)
	if title == "" || len(title) > maxTitleBytes || utf8.RuneCountInString(request.Description) > maxDescriptionRunes {
		return preparedPublish{}, ErrInvalidPublish
	}
	if len(request.ImageIDs) < minImages || len(request.ImageIDs) > maxImages {
		return preparedPublish{}, ErrInvalidPublish
	}
	seenIDs := make(map[int]struct{}, len(request.ImageIDs))
	for _, imageID := range request.ImageIDs {
		if imageID <= 0 {
			return preparedPublish{}, ErrInvalidPublish
		}
		if _, exists := seenIDs[imageID]; exists {
			return preparedPublish{}, ErrInvalidPublish
		}
		seenIDs[imageID] = struct{}{}
	}

	tags := extractTags(title, request.Description)
	if len(tags) > maxTags {
		return preparedPublish{}, ErrInvalidPublish
	}
	for _, tag := range tags {
		if utf8.RuneCountInString(tag) > maxTagRunes {
			return preparedPublish{}, ErrInvalidPublish
		}
	}
	return preparedPublish{
		title:       title,
		description: request.Description,
		imageIDs:    append([]int(nil), request.ImageIDs...),
		tags:        tags,
	}, nil
}

func extractTags(title, description string) []string {
	seen := make(map[string]struct{})
	tags := make([]string, 0)
	for _, text := range []string{title, description} {
		for _, match := range tagPattern.FindAllStringSubmatch(text, -1) {
			name := strings.ToLower(match[1])
			if _, exists := seen[name]; exists {
				continue
			}
			seen[name] = struct{}{}
			tags = append(tags, name)
		}
	}
	return tags
}

func (s *NoteService) Publish(ctx context.Context, authorID int, request PublishRequest) (int, error) {
	if authorID <= 0 {
		return 0, ErrInvalidPublish
	}
	prepared, err := preparePublish(request)
	if err != nil {
		return 0, err
	}

	images, err := s.noteRepo.FindImagesByIDs(ctx, prepared.imageIDs)
	if err != nil {
		return 0, err
	}
	imagesByID := make(map[int]noteimage.Image, len(images))
	for _, image := range images {
		imagesByID[image.ID] = image
	}
	for _, imageID := range prepared.imageIDs {
		if _, exists := imagesByID[imageID]; !exists {
			return 0, fmt.Errorf("%w: %d", ErrImageNotFound, imageID)
		}
	}
	for _, imageID := range prepared.imageIDs {
		if imagesByID[imageID].UploaderID != authorID {
			return 0, fmt.Errorf("%w: %d", ErrImageNotOwned, imageID)
		}
	}

	var noteID int
	err = s.noteRepo.WithTransaction(ctx, func(txRepo *NoteRepo) error {
		record := &Note{AuthorID: authorID, Title: prepared.title, Description: prepared.description}
		if err := txRepo.CreateNote(ctx, record); err != nil {
			return err
		}
		noteID = record.ID
		for position, imageID := range prepared.imageIDs {
			if err := txRepo.CreateNoteImage(ctx, &NoteImage{NoteID: noteID, ImageID: imageID, Position: position}); err != nil {
				return err
			}
		}

		noteTags := make([]NoteTag, 0, len(prepared.tags))
		for _, name := range prepared.tags {
			tag, err := txRepo.CreateOrFindTag(ctx, name)
			if err != nil {
				return err
			}
			noteTags = append(noteTags, NoteTag{NoteID: noteID, TagID: tag.ID})
		}
		if len(noteTags) > 0 {
			if err := txRepo.CreateNoteTags(ctx, noteTags); err != nil {
				return err
			}
		}
		// 与笔记及关联在同一事务提交，后台只轮询已提交的待发事件。
		return txRepo.createTimelineOutbox(ctx, &timeline.Outbox{
			NoteID: noteID, CreatedAtMS: record.CreatedAt.UnixMilli(),
		})
	})
	if err != nil {
		return 0, err
	}
	return noteID, nil
}

func (s *NoteService) GetDetail(ctx context.Context, noteID int) (*NoteDetailResponse, error) {
	if noteID <= 0 {
		return nil, ErrInvalidNoteID
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.cache == nil {
		return s.noteRepo.FindDetailByID(ctx, noteID)
	}

	cacheKey, lockKey := s.detailCacheKeys(noteID)
	cached, err := s.readDetailCache(ctx, cacheKey, noteID)
	if err == nil {
		return cached, nil
	}
	if !isRebuildableDetailCacheState(err) {
		log.Printf("read detail cache for note %d failed: %v", noteID, err)
		return s.queryAndCacheDetail(ctx, noteID, cacheKey)
	}
	if errors.Is(err, errInvalidDetailCache) {
		log.Printf("invalid detail cache for note %d: %v", noteID, err)
	}

	token, err := newDetailLockToken()
	if err != nil {
		log.Printf("create detail lock token for note %d failed: %v", noteID, err)
		return s.queryAndCacheDetail(ctx, noteID, cacheKey)
	}
	lockCtx, cancel := context.WithTimeout(ctx, detailRedisTimeout)
	locked, err := s.cache.TryLock(lockCtx, lockKey, token, detailLockTTL)
	cancel()
	if err != nil {
		log.Printf("acquire detail lock for note %d failed: %v", noteID, err)
		return s.queryAndCacheDetail(ctx, noteID, cacheKey)
	}
	if !locked {
		return s.waitForDetailCache(ctx, noteID, cacheKey)
	}

	// Register cleanup before the lock's second cache read so every later return unlocks.
	defer s.releaseDetailLock(noteID, lockKey, token)
	cached, err = s.readDetailCache(ctx, cacheKey, noteID)
	if err == nil {
		return cached, nil
	}
	if !errors.Is(err, errDetailCacheMiss) {
		log.Printf("recheck detail cache for note %d failed: %v", noteID, err)
	}
	return s.queryAndCacheDetail(ctx, noteID, cacheKey)
}

func (s *NoteService) detailCacheKeys(noteID int) (string, string) {
	return s.cache.NoteDetailKey(noteID), s.cache.Key("note:detail:lock:id=%d", noteID)
}

func (s *NoteService) waitForDetailCache(ctx context.Context, noteID int, cacheKey string) (*NoteDetailResponse, error) {
	for attempt := 0; attempt < detailMaxPolls; attempt++ {
		timer := time.NewTimer(detailPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}

		cached, err := s.readDetailCache(ctx, cacheKey, noteID)
		if err == nil {
			return cached, nil
		}
		if errors.Is(err, errDetailCacheMiss) {
			continue
		}
		if errors.Is(err, errInvalidDetailCache) {
			log.Printf("invalid detail cache while waiting for note %d: %v", noteID, err)
			continue
		}
		log.Printf("read detail cache while waiting for note %d failed: %v", noteID, err)
		return s.queryAndCacheDetail(ctx, noteID, cacheKey)
	}
	return s.queryAndCacheDetail(ctx, noteID, cacheKey)
}

func (s *NoteService) readDetailCache(ctx context.Context, key string, noteID int) (*NoteDetailResponse, error) {
	readCtx, cancel := context.WithTimeout(ctx, detailRedisTimeout)
	data, err := s.cache.GetBytes(readCtx, key)
	cancel()
	if errors.Is(err, redis.Nil) {
		return nil, errDetailCacheMiss
	}
	if err != nil {
		return nil, err
	}
	if err := validateDetailCacheShape(data); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidDetailCache, err)
	}
	var detail NoteDetailResponse
	if err := json.Unmarshal(data, &detail); err != nil {
		return nil, fmt.Errorf("%w: decode: %v", errInvalidDetailCache, err)
	}
	if err := validateDetailResponse(&detail, noteID); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidDetailCache, err)
	}
	return &detail, nil
}

func validateDetailCacheShape(data []byte) error {
	var fields struct {
		ID          *int       `json:"id"`
		Title       *string    `json:"title"`
		Description *string    `json:"description"`
		CreatedAt   *time.Time `json:"created_at"`
		Author      *struct {
			ID        *int    `json:"id"`
			Username  *string `json:"username"`
			AvatarURL *string `json:"avatar_url"`
		} `json:"author"`
		Images *[]struct {
			ID  *int    `json:"id"`
			URL *string `json:"url"`
		} `json:"images"`
		Tags *[]string `json:"tags"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("decode required detail fields: %w", err)
	}
	if fields.ID == nil || fields.Title == nil || fields.Description == nil || fields.CreatedAt == nil ||
		fields.Author == nil || fields.Author.ID == nil || fields.Author.Username == nil || fields.Author.AvatarURL == nil ||
		fields.Images == nil || fields.Tags == nil {
		return errors.New("cached detail is missing required fields")
	}
	for _, image := range *fields.Images {
		if image.ID == nil || image.URL == nil {
			return errors.New("cached detail image is missing required fields")
		}
	}
	return nil
}

func validateDetailResponse(detail *NoteDetailResponse, noteID int) error {
	if detail == nil || detail.ID != noteID || strings.TrimSpace(detail.Title) == "" || detail.CreatedAt.IsZero() ||
		detail.Author.ID <= 0 || strings.TrimSpace(detail.Author.Username) == "" ||
		detail.Images == nil || len(detail.Images) == 0 || len(detail.Images) > maxImages ||
		detail.Tags == nil || len(detail.Tags) > maxTags {
		return errors.New("required detail fields are missing")
	}
	for _, image := range detail.Images {
		if image.ID <= 0 || image.URL == "" {
			return errors.New("invalid image entry")
		}
	}
	for _, tag := range detail.Tags {
		if tag == "" {
			return errors.New("invalid tag entry")
		}
	}
	return nil
}

func isRebuildableDetailCacheState(err error) bool {
	return errors.Is(err, errDetailCacheMiss) || errors.Is(err, errInvalidDetailCache)
}

func (s *NoteService) queryAndCacheDetail(ctx context.Context, noteID int, cacheKey string) (*NoteDetailResponse, error) {
	detail, err := s.noteRepo.FindDetailByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if s.cache == nil {
		return detail, nil
	}
	data, err := json.Marshal(detail)
	if err != nil {
		log.Printf("encode detail cache for note %d failed: %v", noteID, err)
		return detail, nil
	}
	writeCtx, cancel := context.WithTimeout(ctx, detailRedisTimeout)
	err = s.cache.SetBytes(writeCtx, cacheKey, data, detailCacheTTL)
	cancel()
	if err != nil {
		log.Printf("write detail cache for note %d failed: %v", noteID, err)
	}
	return detail, nil
}

func (s *NoteService) releaseDetailLock(noteID int, lockKey, token string) {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), detailRedisTimeout)
	defer cancel()
	released, err := s.cache.ReleaseLock(cleanupCtx, lockKey, token)
	if err != nil {
		log.Printf("release detail lock for note %d failed: %v", noteID, err)
		return
	}
	if !released {
		log.Printf("detail lock for note %d is no longer owned during release", noteID)
	}
}

func newDetailLockToken() (string, error) {
	var raw [16]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}
