package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"video_transcoder/internal/config"
	"video_transcoder/internal/transcoder"
)

func main2() {
	cfg := config.Load()

	if err := clearDir(cfg.TempVideoDir); err != nil {
		log.Fatalf("Failed to clear temp directory %q: %v", cfg.TempVideoDir, err)
	}
	log.Printf("Cleared temp directory: %s", cfg.TempVideoDir)

	destDir := filepath.Join(cfg.TempVideoDir, "vid_001")
	videoName := "vid001.mp4"

	log.Printf("Starting transcoding for %s", filepath.Join(destDir, videoName))

	if err := transcoder.StartTranscoding(destDir, videoName); err != nil {
		log.Fatalf("Transcoding failed: %v", err)
	}

	log.Println("Transcoding completed successfully!")
}

// clearDir removes all files and subdirectories inside dir while keeping dir itself.
// If dir does not exist yet, it creates it.
func clearDir(dir string) error {
	clean := filepath.Clean(dir)
	if clean == "" || clean == "." || clean == string(filepath.Separator) || clean == filepath.VolumeName(clean)+string(filepath.Separator) {
		return fmt.Errorf("refusing to clear unsafe path %q", dir)
	}

	if err := os.MkdirAll(clean, 0o755); err != nil {
		return err
	}

	entries, err := os.ReadDir(clean)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(clean, entry.Name())); err != nil {
			return err
		}
	}

	return nil
}
