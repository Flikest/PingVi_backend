package rabbitmq

import (
	"context"
	"fmt"
	"log"
	"sync"
)

type Handler func(ctx context.Context, body []byte) error

type Consumer struct {
	client      *Client
	queueName   string
	consumerTag string
}

func NewConsumer(client *Client, queueName, consumerTag string) (*Consumer, error) {
	if err := client.DeclareQueue(queueName); err != nil {
		return nil, fmt.Errorf("declare queue %s: %w", queueName, err)
	}

	if err := client.Channel.Qos(1, 0, false); err != nil {
		return nil, fmt.Errorf("set qos: %w", err)
	}

	return &Consumer{
		client:      client,
		queueName:   queueName,
		consumerTag: consumerTag,
	}, nil
}

func (c *Consumer) Start(ctx context.Context, handler Handler) error {
	msgs, err := c.client.Channel.Consume(
		c.queueName,
		c.consumerTag,
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()
		for d := range msgs {
			if err := handler(context.Background(), d.Body); err != nil {
				log.Printf("ошибка обработки нотификации: %v", err)
				_ = d.Nack(false, true)
				continue
			}

			_ = d.Ack(false)
		}
	}()

	<-ctx.Done()

	if err := c.client.Channel.Cancel(c.consumerTag, false); err != nil {
		return fmt.Errorf("cancel consumer: %w", err)
	}

	wg.Wait()
	return nil
}
