package feed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	rediscache "backend/internal/cache"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

var errInvalidList = errors.New("invalid list request")
var errListCacheRead = errors.New("list cache read failed")

const listRedisTimeout = 50 * time.Millisecond

type FeedService struct {
	noteRepo *FeedRepo
	cache    *rediscache.Client
	// 同一进程内，相同 key 的重叠查询通过 singleflight 合并。
	listGroup singleflight.Group
	// listMu 保护进程内列表项缓存；缓存仅保存公开字段。
	listMu    sync.Mutex
	listCache map[int]localListEntry
}

func NewFeedService(repo *FeedRepo, cache *rediscache.Client) *FeedService {
	return &FeedService{noteRepo: repo, cache: cache}
}

type localListEntry struct {
	item    ListNote
	expires time.Time
}

func (s *FeedService) timelineKey() string   { return s.cache.LatestTimelineKey() }
func (s *FeedService) listKey(id int) string { return s.cache.NoteListEntityKey(id) }

// ForgetNote 移除本进程首页服务持有的笔记实体缓存。
func (s *FeedService) ForgetNote(noteID int) {
	s.listMu.Lock()
	delete(s.listCache, noteID)
	s.listMu.Unlock()
}
func validListNote(n ListNote, id int) bool {
	return n.ID == id && id > 0 && strings.TrimSpace(n.Title) != "" && n.CoverURL != "" && !n.CreatedAt.IsZero() && n.Author.ID > 0 && strings.TrimSpace(n.Author.Username) != ""
}

// ListLatest 先处理参数，再查询列表并生成毫秒游标。
func (s *FeedService) ListLatest(ctx context.Context, req ListLatestRequest) (ListLatestResponse, error) {
	result := ListLatestResponse{NoteList: make([]ListNote, 0)}
	if req.LatestTime < 0 {
		return result, errInvalidList
	}
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	items, err := s.listLatest(ctx, req.Limit, req.LatestTime)
	if err != nil {
		return result, err
	}
	result.NoteList = items
	if len(items) > 0 {
		result.NextTime = items[len(items)-1].CreatedAt.UnixMilli()
	}
	result.HasMore = len(items) == req.Limit
	return result, nil
}

// listLatest 根据时间线最旧时间分流：缓存覆盖的范围先查 Redis，更早的范围查 MySQL。
func (s *FeedService) listLatest(ctx context.Context, limit int, before int64) ([]ListNote, error) {
	if s.cache == nil {
		return s.listPage(ctx, limit, before)
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		readCtx, cancel := context.WithTimeout(ctx, listRedisTimeout)
		oldest, err := s.cache.TimelineOldest(readCtx, s.timelineKey())
		cancel()
		if err != nil {
			log.Printf("read timeline failed: %v", err)
			return s.listPage(ctx, limit, before)
		}
		if len(oldest) == 0 {
			// 时间线为空时，同进程的重叠请求合并为一次最近 1000 条的重建。
			value, err, _ := s.listGroup.Do("timeline:rebuild", func() (interface{}, error) {
				notes, err := s.noteRepo.latestNotes(ctx, 1000, 0)
				if err != nil {
					return nil, err
				}
				if len(notes) == 0 {
					return false, nil
				}
				members := make([]redis.Z, 0, len(notes))
				for _, n := range notes {
					members = append(members, redis.Z{Score: float64(n.CreatedAt.UnixMilli()), Member: strconv.Itoa(n.ID)})
				}
				writeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				err = s.cache.RebuildTimeline(writeCtx, s.timelineKey(), members, 1000)
				// 按已确认的重建规则，写入失败不向调用方返回错误；之后重新读取时间线。
				// 若持续读取为空且写入失败，可能反复重建，直到请求结束或状态恢复。
				if err == nil {
					if e := s.cache.Expire(writeCtx, s.timelineKey(), 5*time.Minute); e != nil {
						log.Printf("expire timeline failed: %v", e)
					}
				}
				cancel()
				return true, nil
			})
			if err != nil {
				return nil, err
			}
			if !value.(bool) {
				return []ListNote{}, nil
			}
			continue
		}
		if before > 0 && before <= int64(oldest[0].Score) {
			return s.listPage(ctx, limit, before)
		}
		// Redis 分值使用毫秒；后续页上限减 1，保证严格早于游标。
		max := "+inf"
		if before > 0 {
			max = strconv.FormatInt(before-1, 10)
		}
		readCtx, cancel = context.WithTimeout(ctx, listRedisTimeout)
		members, err := s.cache.TimelineIDs(readCtx, s.timelineKey(), max, limit)
		cancel()
		if err != nil {
			log.Printf("read timeline ids failed: %v", err)
			return s.listPage(ctx, limit, before)
		}
		ids := make([]int, 0, len(members))
		for _, m := range members {
			id, e := strconv.Atoi(m)
			if e != nil || id <= 0 {
				log.Printf("invalid timeline member %q", m)
				return s.listPage(ctx, limit, before)
			}
			ids = append(ids, id)
		}
		items, err := s.listItems(ctx, ids)
		if errors.Is(err, errListCacheRead) {
			return s.listPage(ctx, limit, before)
		}
		if err != nil {
			return nil, err
		}
		if len(items) < limit {
			// 已取得的列表项可能少于索引中的 ID；从最后一条之后补齐缺额。
			cursor := before
			if len(items) > 0 {
				cursor = items[len(items)-1].CreatedAt.UnixMilli()
			}
			more, err := s.listPage(ctx, limit-len(items), cursor)
			if err != nil {
				return nil, err
			}
			items = append(items, more...)
		}
		return items, nil
	}
}

// listPage 按条数和游标合并并发的数据库查询，查询失败直接上抛。
func (s *FeedService) listPage(ctx context.Context, limit int, before int64) ([]ListNote, error) {
	key := fmt.Sprintf("page:%d:%d", limit, before)
	value, err, _ := s.listGroup.Do(key, func() (interface{}, error) {
		notes, err := s.noteRepo.latestNotes(ctx, limit, before)
		if err != nil {
			return nil, err
		}
		return s.noteRepo.listItemsForNotes(ctx, notes)
	})
	if err != nil {
		return nil, err
	}
	return value.([]ListNote), nil
}

// putLocal 写入 5 秒的进程内缓存，并顺带清理已过期的条目。
func (s *FeedService) putLocal(item ListNote) {
	s.listMu.Lock()
	defer s.listMu.Unlock()
	if s.listCache == nil {
		s.listCache = make(map[int]localListEntry)
	}
	now := time.Now()
	for id, entry := range s.listCache {
		if now.After(entry.expires) {
			delete(s.listCache, id)
		}
	}
	s.listCache[item.ID] = localListEntry{item: item, expires: now.Add(5 * time.Second)}
}

// listItems 按本地缓存、Redis、MySQL 的顺序获取列表项，最后恢复传入的 ID 顺序。
func (s *FeedService) listItems(ctx context.Context, ids []int) ([]ListNote, error) {
	items := make(map[int]ListNote, len(ids))
	missing := make([]int, 0)
	s.listMu.Lock()
	for _, id := range ids {
		e, ok := s.listCache[id]
		if ok && time.Now().Before(e.expires) {
			items[id] = e.item
		} else {
			missing = append(missing, id)
		}
	}
	s.listMu.Unlock()
	if len(missing) > 0 {
		// Redis 只批量查询本地未命中的 ID；无效内容继续回源。
		keys := make([]string, len(missing))
		for i, id := range missing {
			keys[i] = s.listKey(id)
		}
		readCtx, cancel := context.WithTimeout(ctx, listRedisTimeout)
		values, err := s.cache.MGet(readCtx, keys...)
		cancel()
		if err != nil {
			log.Printf("read list item cache failed: %v", err)
			return nil, errListCacheRead
		}
		remaining := make([]int, 0, len(missing))
		for i, id := range missing {
			var item ListNote
			var data string
			if err == nil && i < len(values) {
				data, _ = values[i].(string)
			}
			if data != "" && json.Unmarshal([]byte(data), &item) == nil && validListNote(item, id) {
				items[id] = item
				s.putLocal(item)
			} else {
				remaining = append(remaining, id)
			}
		}
		missing = remaining
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	// 每个缺失 ID 独立回源；同 ID 的重叠查询由 singleflight 合并。
	for _, id := range missing {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			value, err, _ := s.listGroup.Do(fmt.Sprintf("entity:%d", id), func() (interface{}, error) {
				item, err := s.noteRepo.listItem(ctx, id)
				if err != nil || item == nil {
					return item, err
				}
				data, err := json.Marshal(item)
				if err == nil {
					key := s.listKey(id)
					// Redis 回填异步执行，不计入本页 WaitGroup；失败只记录日志。
					go func() {
						writeCtx, cancel := context.WithTimeout(context.Background(), listRedisTimeout)
						defer cancel()
						if err := s.cache.SetBytes(writeCtx, key, data, time.Hour); err != nil {
							log.Printf("write list item cache failed: %v", err)
						}
					}()
				} else {
					log.Printf("encode list item failed: %v", err)
				}
				return item, nil
			})
			if err != nil {
				// 多个任务共享结果和错误，需要保护并发写入。
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			item, _ := value.(*ListNote)
			if item != nil {
				mu.Lock()
				items[id] = *item
				mu.Unlock()
				s.putLocal(*item)
			}
		}(id)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	// map 不保证顺序，按时间线返回的 ID 顺序组装。
	ordered := make([]ListNote, 0, len(ids))
	for _, id := range ids {
		if item, ok := items[id]; ok {
			ordered = append(ordered, item)
		}
	}
	return ordered, nil
}
