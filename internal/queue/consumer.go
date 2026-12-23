package queue

import (
	"context"
	"fmt"
	"log"
	"time"
	"video_transcoder/internal/datatransfer"
	"video_transcoder/internal/transcoder"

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

	if _, err := ch.QueueDeclare(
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


			//MAIN CODE WE NEED TO PUT IN OUR OWN MESSAGE QUEUE
			//!!
			//!!

			//Download loop
			var destDir, videoName string
			var downloadErr error
			for attempt := 1; attempt <= 3; attempt++ {
				destDir, videoName, downloadErr = datatransfer.Download(msg.Body)
				if downloadErr == nil {
					break
				}
				log.Printf("download attempt %d/3 failed: %v", attempt, downloadErr)
				if attempt < 3 {
					time.Sleep(time.Duration(attempt) * time.Second)
				}
			}
			if downloadErr != nil {
				datatransfer.DeleteData(destDir)
				_ = msg.Nack(false, false)
				continue
			}
			
			//Transcode loop
			var transcodeErr error
			for attempt := 1; attempt <= 3; attempt++ {
				transcodeErr = transcoder.StartTranscoding(destDir, videoName)
				if transcodeErr == nil {
					break
				}
				log.Printf("transcode attempt %d/3 failed: %v", attempt, transcodeErr)
				if attempt < 3 {
					time.Sleep(time.Duration(attempt) * time.Second)
				}
			}
			if transcodeErr != nil {
				datatransfer.DeleteData(destDir)
				_ = msg.Nack(false, false)
				continue
			}
			
			// Upload loop
			var uploadErr error
			for attempt := 1; attempt <= 3; attempt++ {
				uploadErr = datatransfer.UploadData(destDir)
				if uploadErr == nil {
					break
				}
				log.Printf("upload attempt %d/3 failed: %v", attempt, uploadErr)
				if attempt < 3 {
					time.Sleep(time.Duration(attempt) * time.Second)
				}
			}
			if uploadErr != nil {
				datatransfer.DeleteData(destDir)
				_ = msg.Nack(false, false)
				continue
			}


			// download->transcode->upload complete. delete the files
			datatransfer.DeleteData(destDir)

			//MAIN CODE END
			//!!
			//!!

			//send acknowledgement
			if err := msg.Ack(false); err != nil {
				return fmt.Errorf("ack message: %w", err)
			}
		}
	}
}