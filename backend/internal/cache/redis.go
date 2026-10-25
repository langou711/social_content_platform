package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Client struct {
	rdb       *redis.Client
	keyPrefix string
}

var ErrRefreshSessionInvalid = errors.New("invalid refresh session")
var ErrAccessSessionInvalid = errors.New("invalid access session")

func NewClient(rdb *redis.Client, keyPrefix string) *Client {
	return &Client{
		rdb:       rdb,
		keyPrefix: keyPrefix,
	}
}

func (c *Client) Key(format string, args ...interface{}) string {
	prefix := ""
	if c != nil {
		prefix = c.keyPrefix
	}
	return prefix + fmt.Sprintf(format, args...)
}

func (c *Client) SetBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

// ReplaceSession 替换当前会话，并删除上一条刷新令牌的反查索引。
// WATCH使读取后的并发修改导致事务取消；重试时须重新读取上一条令牌。
func (c *Client) ReplaceSession(ctx context.Context, userID int, accessToken, refreshToken string, accessTTL, refreshTTL time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	if accessTTL <= 0 || refreshTTL <= 0 {
		return errors.New("redis entry TTL must be positive")
	}
	refreshKey := c.Key("user:%d:refresh", userID)
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := c.rdb.Watch(ctx, func(tx *redis.Tx) error {
			oldRefresh, err := tx.Get(ctx, refreshKey).Result()
			if err != nil && !errors.Is(err, redis.Nil) {
				return err
			}
			cmds, err := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				if oldRefresh != "" {
					pipe.Del(ctx, c.Key("refresh:%s", oldRefresh))
				}
				pipe.Set(ctx, c.Key("user:%d", userID), []byte(accessToken), accessTTL)
				pipe.Set(ctx, refreshKey, []byte(refreshToken), refreshTTL)
				pipe.Set(ctx, c.Key("refresh:%s", refreshToken), []byte(fmt.Sprint(userID)), refreshTTL)
				return nil
			})
			if err != nil {
				return err
			}
			// Redis事务执行错误不会自动回滚，仍须检查命令错误。
			for _, cmd := range cmds {
				if err := cmd.Err(); err != nil {
					return err
				}
			}
			return nil
		}, refreshKey)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}
	return fmt.Errorf("replace session conflicts: %w", redis.TxFailedErr)
}

// RefreshAccessToken 仅更新访问键，不更换刷新令牌或延长刷新会话有效期。
// 监视两条刷新键，防止读取后退出、重新登录或到期导致旧请求回写。
func (c *Client) RefreshAccessToken(ctx context.Context, userID int, refreshToken, accessToken string, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	if ttl <= 0 {
		return errors.New("redis entry TTL must be positive")
	}
	refreshKey := c.Key("user:%d:refresh", userID)
	indexKey := c.Key("refresh:%s", refreshToken)
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := c.rdb.Watch(ctx, func(tx *redis.Tx) error {
			currentRefresh, err := tx.Get(ctx, refreshKey).Result()
			if errors.Is(err, redis.Nil) {
				return ErrRefreshSessionInvalid
			}
			if err != nil {
				return err
			}
			if currentRefresh != refreshToken {
				return ErrRefreshSessionInvalid
			}
			ownerID, err := tx.Get(ctx, indexKey).Result()
			if errors.Is(err, redis.Nil) {
				return ErrRefreshSessionInvalid
			}
			if err != nil {
				return err
			}
			if ownerID != fmt.Sprint(userID) {
				return ErrRefreshSessionInvalid
			}
			cmds, err := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Set(ctx, c.Key("user:%d", userID), []byte(accessToken), ttl)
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
		}, refreshKey, indexKey)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}
	return fmt.Errorf("refresh session conflicts: %w", redis.TxFailedErr)
}

// ReplaceAccessToken 仅在当前访问令牌仍匹配时替换它，不修改刷新键或其有效期。
// WATCH冲突后重新比较原请求令牌，不能把已经退出的会话写回来。
func (c *Client) ReplaceAccessToken(ctx context.Context, userID int, oldToken, newToken string, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	if ttl <= 0 || oldToken == "" || newToken == "" {
		return errors.New("access tokens and positive TTL are required")
	}
	key := c.Key("user:%d", userID)
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := c.rdb.Watch(ctx, func(tx *redis.Tx) error {
			current, err := tx.Get(ctx, key).Result()
			if errors.Is(err, redis.Nil) {
				return ErrAccessSessionInvalid
			}
			if err != nil {
				return err
			}
			if current != oldToken {
				return ErrAccessSessionInvalid
			}
			cmds, err := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Set(ctx, key, []byte(newToken), ttl)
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
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}
	return fmt.Errorf("replace access token conflicts: %w", redis.TxFailedErr)
}

func (c *Client) GetBytes(ctx context.Context, key string) ([]byte, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("redis client not initialized")
	}
	return c.rdb.Get(ctx, key).Bytes()
}

func (c *Client) Del(ctx context.Context, keys ...string) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return c.rdb.Del(ctx, keys...).Err()
}
