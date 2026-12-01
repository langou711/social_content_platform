package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

func (c *Client) LatestTimelineKey() string { return c.Key("note:timeline:latest") }

func (c *Client) RemoveTimelineNote(ctx context.Context, noteID int) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return c.rdb.ZRem(ctx, c.LatestTimelineKey(), fmt.Sprint(noteID)).Err()
}

func (c *Client) TimelineOldest(ctx context.Context, key string) ([]redis.Z, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("redis client not initialized")
	}
	return c.rdb.ZRangeWithScores(ctx, key, 0, 0).Result()
}

func (c *Client) TimelineIDs(ctx context.Context, key, max string, limit int) ([]string, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("redis client not initialized")
	}
	return c.rdb.ZRevRangeByScore(ctx, key, &redis.ZRangeBy{Max: max, Min: "-inf", Count: int64(limit)}).Result()
}

func (c *Client) MGet(ctx context.Context, keys ...string) ([]interface{}, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("redis client not initialized")
	}
	return c.rdb.MGet(ctx, keys...).Result()
}

// RebuildTimeline 合并已有成员并裁剪，重建成功后的 TTL 由列表服务设置。
func (c *Client) RebuildTimeline(ctx context.Context, key string, members []redis.Z, max int) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return writeTimeline(ctx, c.rdb, key, members, max)
}

func (c *Client) Expire(ctx context.Context, key string, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return c.rdb.Expire(ctx, key, ttl).Err()
}

// AddExistingTimeline 只更新已有的时间线，原有 TTL 继续倒计时。
func (c *Client) AddExistingTimeline(ctx context.Context, key string, id int, millis int64, max int) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	members := []redis.Z{{Score: float64(millis), Member: fmt.Sprint(id)}}
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		// 检查与提交之间发生并发修改或过期时，EXEC 冲突，下一轮重新检查键。
		err := c.rdb.Watch(ctx, func(tx *redis.Tx) error {
			exists, err := tx.Exists(ctx, key).Result()
			if err != nil || exists == 0 {
				return err
			}
			return writeTimeline(ctx, tx, key, members, max)
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}
	return fmt.Errorf("update timeline conflicts: %w", redis.TxFailedErr)
}

// writeTimeline 将写入和裁剪放在同一个事务中，分值较低的旧成员先被裁掉。
func writeTimeline(ctx context.Context, client redis.Cmdable, key string, members []redis.Z, max int) error {
	cmds, err := client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		if len(members) > 0 {
			pipe.ZAdd(ctx, key, members...)
		}
		pipe.ZRemRangeByRank(ctx, key, 0, -int64(max)-1)
		return nil
	})
	if err != nil {
		return err
	}
	for _, cmd := range cmds {
		if err := cmd.Err(); err != nil {
			return err
		}
	}
	return nil
}
