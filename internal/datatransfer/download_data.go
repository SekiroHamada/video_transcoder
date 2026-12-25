package datatransfer

import (
	"log"
	"os"
)

func Download(body []byte) (destDir, videoName string, Error error){
	log.Printf("Received Message payload: %s",string(body));
	return "", "", nil
}



func DeleteData(destDir string) {
	if destDir == "" {
		return
	}
	if err := os.RemoveAll(destDir); err != nil {
		log.Printf("failed to delete %q: %v", destDir, err)
	}
}