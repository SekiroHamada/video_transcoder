package datatransfer

import (
	"log"
	"os"
)

func Download(body []byte) (destDir, videoName string, Error error){
	return "wd", "v", nil
}



func DeleteData(destDir string) {
	if destDir == "" {
		return
	}
	if err := os.RemoveAll(destDir); err != nil {
		log.Printf("failed to delete %q: %v", destDir, err)
	}
}