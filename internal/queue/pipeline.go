package queue

import (
	"fmt"
	"log"
	"os"
	"time"

	"video_transcoder/internal/datatransfer"
	"video_transcoder/internal/transcoder"
)

// processJob runs Download -> Transcode -> Upload in independent 3-attempt loops.
func processJob(body []byte) error {
	var destDir, videoName string

	// Runs automatically whether the job fails at any stage or succeeds.
	// (Comment this out temporarily if you want to inspect output files while UploadData is a placeholder.)
	defer func() {
		DeleteData(destDir)
	}()

	// 1. Download loop (3 attempts)
	var downloadErr error
	for attempt := 1; attempt <= 3; attempt++ {
		destDir, videoName, downloadErr = datatransfer.Download(body)
		if downloadErr == nil {
			break
		}
		log.Printf("download attempt %d/3 failed: %v", attempt, downloadErr)
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
	}
	if downloadErr != nil {
		return fmt.Errorf("download failed: %w", downloadErr)
	}

	// 2. Transcode loop (3 attempts)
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
		return fmt.Errorf("transcode failed: %w", transcodeErr)
	}

	// 3. Upload loop (3 attempts)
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
		return fmt.Errorf("upload failed: %w", uploadErr)
	}

	return nil
}

// DeleteData removes the job's entire temporary directory.
func DeleteData(destDir string) {
	if destDir == "" {
		return
	}
	if err := os.RemoveAll(destDir); err != nil {
		log.Printf("failed to delete %q: %v", destDir, err)
	}
}
