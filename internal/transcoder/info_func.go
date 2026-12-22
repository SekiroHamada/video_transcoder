package transcoder

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

//return video duration in seconds
func VideoDuration(videoPath string) (float64, error) {
	cmd := exec.Command(
		"ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoPath,
	)

	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe failed: %w", err)
	}

	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("Invalid Duration: %w", err)
	}

	return seconds, nil

}

//return videoQuality
func VideoQuality(videoPath string) (string ,error) {
	cmd:= exec.Command(
		"ffprobe",
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=height",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoPath,
	)
	out, err:=cmd.Output()
	if err!=nil {
		return "", fmt.Errorf("ffprobe failed: %w",err)
	}

	height, err:= strconv.Atoi(strings.TrimSpace(string(out)))
	if err!=nil {
		return "", fmt.Errorf("Invalid Height: %w",err)
	}

	switch {
	case height >= 1080:
		return "1080p", nil
	case height >= 720:
		return "720p", nil
	case height >= 480:
		return "480p", nil
	case height >= 360:
		return "360p", nil
	default:
		return fmt.Sprintf("%dp", height), nil
	}
}


