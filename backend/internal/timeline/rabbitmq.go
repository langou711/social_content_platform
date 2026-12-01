package timeline

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"backend/internal/cache"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

const (
	exchangeName = "redb.note.timeline"
	queueName    = "redb.note.timeline.update"
	routingKey   = "note.timeline.publish"
)

// Run 维持投递和消费。连接或任一 Channel 关闭后重新建立整条链。
func Run(ctx context.Context, url string, db *gorm.DB, cache *cache.Client) {
	for ctx.Err() == nil {
		err := runConnection(ctx, url, db, cache)
		if ctx.Err() != nil {
			return
		}
		log.Printf("RabbitMQ 时间线连接中断，5 秒后重试: %v", err)
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func runConnection(ctx context.Context, url string, db *gorm.DB, cache *cache.Client) error {
	conn, err := amqp.DialConfig(url, amqp.Config{Dial: amqp.DefaultDial(5 * time.Second)})
	if err != nil {
		return err
	}
	closeConnection := sync.OnceFunc(func() { _ = conn.CloseDeadline(time.Now().Add(time.Second)) })
	stop := context.AfterFunc(ctx, closeConnection)
	defer stop()
	defer closeConnection()

	publisher, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := publisher.ExchangeDeclare(exchangeName, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := publisher.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
		return err
	}
	if err := publisher.QueueBind(queueName, routingKey, exchangeName, false, nil); err != nil {
		return err
	}

	consumer, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := consumer.Qos(10, 0, false); err != nil {
		return err
	}
	deliveries, err := consumer.Consume(queueName, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	publisherClosed := publisher.NotifyClose(make(chan *amqp.Error, 1))
	pollCtx, cancelPoll := context.WithCancel(ctx)
	pollDone := make(chan struct{})
	go func() {
		defer close(pollDone)
		pollOutbox(pollCtx, db, func(event Event) error {
			return publishEvent(pollCtx, publisher, event)
		})
	}()
	defer func() {
		cancelPoll()
		// 关闭连接以解除可能仍阻塞在 AMQP 写入中的轮询协程。
		closeConnection()
		<-pollDone
	}()
	log.Printf("RabbitMQ 时间线已开始消费 %s", queueName)

	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-publisherClosed:
			if ok {
				return err
			}
			return errors.New("时间线发布 Channel 已关闭")
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("时间线消费 Channel 已关闭")
			}
			if err := handleDelivery(ctx, cache, delivery); err != nil {
				return err
			}
		}
	}
}

func publishEvent(ctx context.Context, ch *amqp.Channel, event Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return ch.PublishWithContext(ctx, exchangeName, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Body:         body,
	})
}

func handleDelivery(ctx context.Context, cache *cache.Client, delivery amqp.Delivery) error {
	var event Event
	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		log.Printf("解析发布时间线消息失败: %v", err)
		return delivery.Ack(false)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	err := cache.AddExistingTimeline(writeCtx, cache.LatestTimelineKey(), event.NoteID, event.CreatedAtMS, 1000)
	if err != nil {
		log.Printf("更新时间线失败，笔记 %d 的消息重新入队: %v", event.NoteID, err)
		return delivery.Nack(false, true)
	}
	// 缺键由 cache.Client 正常返回，交给下一次首页读取重建。
	return delivery.Ack(false)
}
