package handlers

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"

	_ "golang.org/x/image/webp"
)

var allowedImageContentTypes = map[string]struct{}{
	"image/png":  {},
	"image/jpeg": {},
	"image/gif":  {},
	"image/webp": {},
}

func detectAllowedImageContentType(data []byte) (string, bool) {
	contentType := http.DetectContentType(data)
	if _, ok := allowedImageContentTypes[contentType]; !ok {
		return "", false
	}
	return contentType, true
}

func isValidImageData(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	if _, ok := detectAllowedImageContentType(data); !ok {
		return false
	}
	_, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil
}
