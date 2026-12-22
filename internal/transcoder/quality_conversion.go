package transcoder

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type qualitySpec struct {
	label  string
	height int
}

// for transcoding different resolution
func TranscodeQuality(videoPath, videoQuality, outDir string) error {
	sourceHeight, err := strconv.Atoi(videoQuality)
	if err != nil {
		return fmt.Errorf("invalid videoQuality %q: %w", videoQuality, err)
	}

	// Ordered highest-first so comparison starts at 1080.
	tiers := []qualitySpec{
		{label: "1080", height: 1080},
		{label: "720", height: 720},
		{label: "480", height: 480},
		{label: "360", height: 360},
	}

	ext := filepath.Ext(videoPath)
	if ext == "" {
		ext = ".mp4"
	}

	for _, tier := range tiers {
		if tier.height > sourceHeight {
			continue
		}

		tierDir := filepath.Join(outDir, tier.label)
		if err := os.MkdirAll(tierDir, 0o755); err != nil {
			return fmt.Errorf("create folder %q: %w", tierDir, err)
		}

		outputFile := filepath.Join(tierDir, "video"+ext)
		scaleFilter := fmt.Sprintf("scale=-2:%d", tier.height)

		cmd := exec.Command(
			"ffmpeg",
			"-y",
			"-i", videoPath,
			"-vf", scaleFilter,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-c:a", "aac",
			outputFile,
		)

		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ffmpeg %sp failed: %w: %s", tier.label, err, stderr.String())
		}
	}

	return nil
}

func ChunkQualityFolders(baseDir string) error {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return fmt.Errorf("read base dir %q: %w", baseDir, err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		qualityDir := filepath.Join(baseDir, entry.Name())
		videoFile, err := findVideoFile(qualityDir)
		if err != nil {
			// Skip folders that don't have a video.* file.
			continue
		}

		playlistPath := filepath.Join(qualityDir, "index.m3u8")
		segmentPattern := filepath.Join(qualityDir, "seg_%05d.ts")

		cmd := exec.Command(
			"ffmpeg",
			"-y",
			"-i", videoFile,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-force_key_frames", "expr:gte(t,n_forced*5)", // keyframe every 5s for clean cuts
			"-c:a", "aac",
			"-f", "hls",
			"-hls_time", "5",
			"-hls_playlist_type", "vod",
			"-start_number", "1",
			"-hls_segment_filename", segmentPattern,
			playlistPath,
		)

		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("chunk %q failed: %w: %s", qualityDir, err, stderr.String())
		}
	}

	return nil
}

func findVideoFile(dir string) (string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}

	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		ext := strings.ToLower(filepath.Ext(name))
		base := strings.TrimSuffix(name, ext)
		if base == "video" && (ext == ".mp4" || ext == ".mkv" || ext == ".mov" || ext == ".webm") {
			return filepath.Join(dir, name), nil
		}
	}

	return "", fmt.Errorf("no video.* file in %q", dir)
}
