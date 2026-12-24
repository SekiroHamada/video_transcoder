package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	TempVideoDir string
	FFmpegBin    string
	RabbitMQURL  string
	QueueName    string
}

func Load() Config {
	return Config{
		TempVideoDir: filepath.Clean(getEnv("TEMP_VIDEO_DIR", "./temp_video_files")),
		FFmpegBin:    getEnv("FFMPEG_BIN", "ffmpeg"),
		RabbitMQURL:  getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		QueueName:    getEnv("RABBITMQ_QUEUE", "transcode_jobs"),
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
