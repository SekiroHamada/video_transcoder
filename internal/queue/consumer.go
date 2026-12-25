package queue

import (
	"context"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const maxConnectRetries = 3

type Consumer struct {
	conn      *amqp.Connection
	ch        *amqp.Channel
	queueName string
}

// NewConsumer connects to RabbitMQ, prepares the queue, and sets QoS prefetch=1.
// Retries up to 3 times before returning a "connection failed" error.
func NewConsumer(url, queueName string) (*Consumer, error) {
	var lastErr error

	for attempt := 1; attempt <= maxConnectRetries; attempt++ {
		consumer, err := connectOnce(url, queueName)
		if err == nil {
			return consumer, nil
		}

		lastErr = err
		if attempt < maxConnectRetries {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
	}

	return nil, fmt.Errorf("connection failed: %w", lastErr)
}

func connectOnce(url, queueName string) (*Consumer, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	if _, err := ch.QueueDeclarePassive(
		queueName,
		true,  // durable
		false, // autoDelete
		false, // exclusive
		false, // noWait
		nil,   // args
	); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare queue %q: %w", queueName, err)
	}

	// Only accept 1 unacknowledged job at a time.
	if err := ch.Qos(1, 0, false); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("set qos: %w", err)
	}

	return &Consumer{
		conn:      conn,
		ch:        ch,
		queueName: queueName,
	}, nil
}

// Close shuts down the AMQP channel and TCP connection.
func (c *Consumer) Close() error {
	var firstErr error
	if c.ch != nil {
		firstErr = c.ch.Close()
	}
	if c.conn != nil {
		if err := c.conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Consume listens for messages and passes each raw payload to handler.
// It blocks until ctx is canceled or the RabbitMQ delivery channel closes.
func (c *Consumer) Consume(ctx context.Context) error {
	deliveries, err := c.ch.Consume(
		c.queueName,
		"",    // consumer tag (auto-generated)
		false, // autoAck: false (we ack manually after handler finishes)
		false, // exclusive
		false, // noLocal
		false, // noWait
		nil,   // args
	)
	if err != nil {
		return fmt.Errorf("start consuming %q: %w", c.queueName, err)
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case msg, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("delivery channel closed")
			}

			//send msg to function to get downloaded, transcoded, and uploaded
			if err := processJob(msg.Body); err != nil {
				log.Printf("job failed: %v", err)
				_ = msg.Nack(false, false)
				continue
			}

			//send acknowledgement
			if err := msg.Ack(false); err != nil {
				return fmt.Errorf("ack message: %w", err)
			}
		}
	}
}