package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	TempVideoDir string
	FFmpegBin    string
}

func Load() Config {
	tempDir := os.Getenv("TEMP_VIDEO_DIR")
	if tempDir == "" {
		tempDir = "./temp_video_files"
	}

	ffmpegBin := os.Getenv("FFMPEG_BIN")
	if ffmpegBin == "" {
		ffmpegBin = "ffmpeg"
	}

	return Config{
		TempVideoDir: filepath.Clean(tempDir),
		FFmpegBin:    ffmpegBin,
	}
}
