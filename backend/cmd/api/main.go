package main

import (
	rediscache "backend/internal/cache"
	"backend/internal/db"
	apphttp "backend/internal/http"
	"backend/internal/notification"
	"backend/internal/timeline"
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		return fmt.Errorf("MYSQL_DSN 未设置")
	}
	if os.Getenv("JWT_SECRET") == "" {
		return fmt.Errorf("JWT_SECRET 未设置")
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		return fmt.Errorf("REDIS_ADDR 未设置")
	}
	rabbitURL := os.Getenv("RABBITMQ_URL")
	if rabbitURL == "" {
		return fmt.Errorf("RABBITMQ_URL 未设置")
	}
	if _, err := amqp.ParseURI(rabbitURL); err != nil {
		return fmt.Errorf("RABBITMQ_URL 格式无效")
	}
	database, err := db.NewDB(dsn)
	if err != nil {
		return fmt.Errorf("数据库连接失败: %w", err)
	}
	sqlDB, err := database.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接池失败: %w", err)
	}
	defer sqlDB.Close()

	log.Println("数据库连接成功")
	if err := db.AutoMigrate(database); err != nil {
		return fmt.Errorf("数据库建表失败: %w", err)
	}
	log.Println("数据库表结构同步成功")

	rdb := redis.NewClient(&redis.Options{
		Addr:                  redisAddr,
		Password:              os.Getenv("REDIS_PASSWORD"),
		DB:                    0,
		DialTimeout:           time.Second,
		ReadTimeout:           500 * time.Millisecond,
		WriteTimeout:          500 * time.Millisecond,
		ContextTimeoutEnabled: true,
		MaxRetries:            -1,
	})
	defer rdb.Close()
	cache := rediscache.NewClient(rdb, "redb:v1:")
	pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	pingErr := rdb.Ping(pingCtx).Err()
	cancel()

	if pingErr != nil {
		log.Printf("Redis连接失败，登录和鉴权暂不可用，连接恢复后可重试: %v", pingErr)
	} else {
		log.Println("Redis连接成功")
	}

	router := apphttp.SetRoutes(database, cache)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	workers.Go(func() {
		timeline.Run(workerCtx, rabbitURL, database, cache)
	})
	workers.Go(func() {
		notification.Run(workerCtx, rabbitURL, database)
	})
	workers.Go(func() {
		notification.RunLike(workerCtx, rabbitURL, database)
	})
	workers.Go(func() {
		db.RunNoteCleanup(workerCtx, database)
	})
	defer func() {
		stopWorker()
		workers.Wait()
	}()
	log.Println("HTTP服务监听 :8080")
	if err := router.Run(":8080"); err != nil {
		return fmt.Errorf("HTTP服务启动失败: %w", err)
	}
	return nil
}
