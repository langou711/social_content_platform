package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

const (
	commentQueue   = "redb.comment.notification"
	likeQueue      = "redb.like.notification"
	publishTimeout = 5 * time.Second
)

// Run 在连接或 Channel 中断后重新建立评论通知的投递和消费。
func Run(ctx context.Context, url string, db *gorm.DB) {
	runQueue(ctx, url, db, commentQueue, dispatchBatch, handleDelivery)
}

// RunLike 维持点赞通知的独立队列，复用评论通知的确认和重连逻辑。
func RunLike(ctx context.Context, url string, db *gorm.DB) {
	runQueue(ctx, url, db, likeQueue, dispatchLikeBatch, handleLikeDelivery)
}

func runQueue[Event any](ctx context.Context, url string, db *gorm.DB, queue string,
	dispatch func(context.Context, *gorm.DB, func(Event) error) error,
	consume func(context.Context, *gorm.DB, amqp.Delivery) error,
) {
	for ctx.Err() == nil {
		err := runConnection(ctx, url, db, queue, dispatch, consume)
		if ctx.Err() != nil {
			return
		}
		log.Printf("RabbitMQ 通知队列 %s 链路中断，5 秒后重试: %v", queue, err)
		if waitRetry(ctx, 5*time.Second) != nil {
			return
		}
	}
}

func waitRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func runConnection[Event any](ctx context.Context, url string, db *gorm.DB, queue string,
	dispatch func(context.Context, *gorm.DB, func(Event) error) error,
	consume func(context.Context, *gorm.DB, amqp.Delivery) error,
) error {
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
	// 持久经典队列保留重入队消息，避免 quorum 队列的默认投递次数上限。
	if _, err := publisher.QueueDeclare(queue, true, false, false, false, amqp.Table{"x-queue-type": "classic"}); err != nil {
		return err
	}
	if err := publisher.Confirm(false); err != nil {
		return err
	}
	confirms := publisher.NotifyPublish(make(chan amqp.Confirmation, 1))
	returns := publisher.NotifyReturn(make(chan amqp.Return, 1))
	publisherClosed := publisher.NotifyClose(make(chan *amqp.Error, 1))

	consumer, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := consumer.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := consumer.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	pollCtx, cancelPoll := context.WithCancel(ctx)
	pollDone := make(chan error, 1)
	go func() {
		defer close(pollDone)
		publish := func(event Event) error {
			publishCtx, cancel := context.WithTimeout(pollCtx, publishTimeout)
			// 关闭连接也能解除仍阻塞的 AMQP 写入。超时后的 Channel 不再复用。
			stopTimeout := context.AfterFunc(publishCtx, closeConnection)
			defer func() {
				stopTimeout()
				cancel()
			}()
			return publishEvent(publishCtx, publisher, confirms, returns, queue, event)
		}
		pollDone <- pollOutbox(pollCtx, func() error {
			return dispatch(pollCtx, db, publish)
		})
	}()
	defer func() {
		cancelPoll()
		closeConnection()
		<-pollDone
	}()
	log.Printf("RabbitMQ 已开始消费通知 %s", queue)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-pollDone:
			return err
		case err := <-publisherClosed:
			if err != nil {
				return err
			}
			return errors.New("通知发布 Channel 已关闭")
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("通知消费 Channel 已关闭")
			}
			if err := consume(ctx, db, delivery); err != nil {
				return err
			}
		}
	}
}

func publishEvent(ctx context.Context, publisher *amqp.Channel, confirms <-chan amqp.Confirmation, returns <-chan amqp.Return, queue string, event any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	// 默认交换机按队列名路由，mandatory 要求无法路由时返回消息。
	if err := publisher.PublishWithContext(ctx, "", queue, true, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: body,
	}); err != nil {
		return err
	}
	return waitForConfirmedRouting(ctx, confirms, returns)
}

func waitForConfirmedRouting(ctx context.Context, confirms <-chan amqp.Confirmation, returns <-chan amqp.Return) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case confirm, ok := <-confirms:
		if !ok {
			return errors.New("通知确认 Channel 已关闭")
		}
		if !confirm.Ack {
			return errors.New("RabbitMQ 否认通知发布")
		}
	}
	// 每个发布 Channel 同时只等一条消息。RabbitMQ 在确认之前返回不可路由消息，
	// AMQP 客户端已按帧顺序把该返回写进缓冲通道，因此收到 Ack 后立即检查即可。
	select {
	case returned, ok := <-returns:
		if !ok {
			return errors.New("通知返回 Channel 已关闭")
		}
		return fmt.Errorf("通知不可路由 (%d %s)", returned.ReplyCode, returned.ReplyText)
	default:
		return ctx.Err()
	}
}
