package main

import (
	"log"
	"path/filepath"

	"video_transcoder/internal/config"
	"video_transcoder/internal/transcoder"
)

func main() {
	cfg := config.Load()

	destDir := filepath.Join(cfg.TempVideoDir, "vid_001")
	videoName := "vid001.mp4"

	log.Printf("Starting transcoding for %s", filepath.Join(destDir, videoName))

	if err := transcoder.StartTranscoding(destDir, videoName); err != nil {
		log.Fatalf("Transcoding failed: %v", err)
	}

	log.Println("Transcoding completed successfully!")
}
