package transcoder

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxRetries = 3

var qualityTiers = []string{"1080", "720", "480", "360"}

type VideoInfo struct {
	Duration float64
	Quality  string
}

// StartTranscoding runs the full transcoding sequence for a video stored in destDir.
// Each step is retried up to 3 times before returning an error.
func StartTranscoding(destDir, videoName string) error {
	videoPath := filepath.Join(destDir, videoName)

	// Step 1: Check if the video is present (3 tries).
	if err := retry(maxRetries, func() error {
		info, err := os.Stat(videoPath)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("%q is a directory", videoPath)
		}
		return nil
	}); err != nil {
		return fmt.Errorf("video not found: %w", err)
	}

	// Step 2: Check video duration and quality (3 tries) and save the info.
	var info VideoInfo
	if err := retry(maxRetries, func() error {
		duration, err := VideoDuration(videoPath)
		if err != nil {
			return err
		}
		if duration <= 0 {
			return errors.New("duration must be greater than 0")
		}

		quality, err := VideoQuality(videoPath)
		if err != nil {
			return err
		}

		info = VideoInfo{
			Duration: duration,
			Quality:  quality,
		}
		return nil
	}); err != nil {
		return fmt.Errorf("corrupted video: %w", err)
	}

	// Step 3: Create resolution folders in destDir (3 tries).
	// Cleans partial folders on every failed attempt (including the 3rd).
	numericQuality := strings.TrimSuffix(info.Quality, "p")
	if err := retry(maxRetries, func() error {
		if err := TranscodeQuality(videoPath, numericQuality, destDir); err != nil {
			_ = deleteData(destDir)
			return err
		}
		return nil
	}); err != nil {
		return fmt.Errorf("error creating resolution: %w", err)
	}

	// Step 4: Chunk each resolution folder into 5s HLS segments (3 tries).
	// Cleans partial chunk files between retries; wipes all tier folders after 3rd failure.
	if err := retry(maxRetries, func() error {
		if err := ChunkQualityFolders(destDir); err != nil {
			_ = deleteChunks(destDir)
			return err
		}
		return nil
	}); err != nil {
		_ = deleteData(destDir)
		return fmt.Errorf("error creating chunks: %w", err)
	}

	return nil
}

func retry(attempts int, fn func() error) error {
	var lastErr error
	for i := 1; i <= attempts; i++ {
		if err := fn(); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if i < attempts {
			time.Sleep(time.Duration(i) * time.Second)
		}
	}
	return lastErr
}

// deleteData removes generated resolution folders from destDir while keeping the original video.
func deleteData(destDir string) error {
	for _, tier := range qualityTiers {
		if err := os.RemoveAll(filepath.Join(destDir, tier)); err != nil {
			return err
		}
	}
	return nil
}

// deleteChunks removes only .ts and .m3u8 files inside each resolution folder,
// keeping the transcoded video.* files intact for the next chunking retry.
func deleteChunks(destDir string) error {
	for _, tier := range qualityTiers {
		tierDir := filepath.Join(destDir, tier)
		entries, err := os.ReadDir(tierDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if ext == ".ts" || ext == ".m3u8" {
				if err := os.Remove(filepath.Join(tierDir, entry.Name())); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
