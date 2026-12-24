package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"video_transcoder/internal/config"
	"video_transcoder/internal/queue"
)

func main() {
	cfg := config.Load()

	// 1. Wipe any leftover files from a previous crash
	if err := clearDir(cfg.TempVideoDir); err != nil {
		log.Fatalf("Failed to clear temp directory: %v", err)
	}

	// 2. Cancel ctx automatically on Ctrl+C or Docker stop (SIGTERM)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 3. Connect to RabbitMQ
	consumer, err := queue.NewConsumer(cfg.RabbitMQURL, cfg.QueueName)
	if err != nil {
		log.Fatalf("Failed to connect to RabbitMQ: %v", err)
	}
	defer consumer.Close()

	log.Printf("Worker started. Waiting for jobs on queue %q...", cfg.QueueName)

	// 4. Block and process messages until shutdown or fatal error
	if err := consumer.Consume(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("Consumer stopped with error: %v", err)
	}

	log.Println("Worker shut down cleanly.")
}

// clearDir ensures dir exists and deletes any leftover files/folders inside it.
func clearDir(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}
