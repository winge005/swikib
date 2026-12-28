package handlers

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func validTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestIsValidImageData(t *testing.T) {
	if !isValidImageData(validTestPNG(t)) {
		t.Fatal("valid PNG rejected")
	}
	if isValidImageData([]byte("<html><script>alert(1)</script></html>")) {
		t.Fatal("HTML accepted as image")
	}
	if isValidImageData(nil) {
		t.Fatal("empty data accepted as image")
	}
}

func TestDetectAllowedImageContentType(t *testing.T) {
	contentType, ok := detectAllowedImageContentType(validTestPNG(t))
	if !ok || contentType != "image/png" {
		t.Fatalf("detectAllowedImageContentType(PNG) = %q, %v; want image/png, true", contentType, ok)
	}
	if _, ok := detectAllowedImageContentType([]byte("<html></html>")); ok {
		t.Fatal("HTML content type accepted")
	}
}

func TestCheckValidExtension(t *testing.T) {
	valid := []string{"a.png", "a.PNG", "a.apng", "a.jpg", "a.jpeg", "a.jfif", "a.gif", "a.webp"}
	for _, name := range valid {
		if !checkValidExtension(name) {
			t.Fatalf("checkValidExtension(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"a.html", "a.svg", "noext", "a.png.html"} {
		if checkValidExtension(name) {
			t.Fatalf("checkValidExtension(%q) = true, want false", name)
		}
	}
}
