package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"swiki/helpers"
	"swiki/persistence"
)

func UploadImageHandler(w http.ResponseWriter, r *http.Request) {
	if (*r).Method == http.MethodOptions {
		_, _ = w.Write([]byte("allowed"))
		return
	}

	uploaded := make(map[string]string)

	if r.Method != http.MethodPost {
		http.Error(w, "only POST allowed", http.StatusMethodNotAllowed)
		return
	}

	log.Printf("Content-Type: %s", r.Header.Get("Content-Type"))

	const maxUpload = 64 << 20 // 64MB for testing
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)

	if err := r.ParseMultipartForm(maxUpload); err != nil {
		http.Error(w, "ParseMultipartForm error: "+err.Error(), http.StatusBadRequest)
		return
	}
	if r.MultipartForm == nil {
		http.Error(w, "no multipart form present", http.StatusBadRequest)
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		http.Error(w, "no files uploaded under key 'files'", http.StatusBadRequest)
		return
	}

	overwrite := strings.EqualFold(r.FormValue("overwrite"), "true")

	for i := range files {
		name := filepath.Base(files[i].Filename)
		if !checkValidExtension(name) {
			uploaded[name] = "extension not allowed"
			continue
		}

		data, err := readUploadedFile(files[i])
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if !isValidImageData(data) {
			uploaded[name] = "invalid image"
			continue
		}

		if persistence.ImageExists(name) {
			if overwrite {
				if persistence.UpdateImage(name, data) {
					uploaded[name] = "overwritten"
				} else {
					uploaded[name] = "overwrite failed"
				}
				continue
			}

			if bytes.Equal(persistence.GetImageFrom(name), data) {
				uploaded[name] = "exists-identical"
			} else {
				uploaded[name] = "exists-different"
			}
			continue
		}

		result := persistence.AddImage(name, data)
		if !result {
			http.Error(w, "{errorText: 'saving image has failed'}", http.StatusBadRequest)
			return
		}

		uploaded[name] = "ok"
	}

	w.Header().Set("Content-Type", "application/json")
	response, err := json.Marshal(uploaded)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	helpers.WriteResponse(w, string(response))

	//file, fileHeader, err := r.FormFile("files")
	//if err != nil {
	//	http.Error(w, err.Error(), http.StatusBadRequest)
	//	return
	//}
	//
	//if err := r.ParseForm(); err != nil {
	//	fmt.Fprintf(w, "ParseForm() err: %v", err)
	//	return
	//}
	//
	//fileName := fileHeader.Filename
	//if !checkValidExtension(fileName) {
	//	http.Error(w, "{errorText: 'File must be an image'}", http.StatusBadRequest)
	//	return
	//}
	//
	//defer file.Close()
	//
	//buf := bytes.NewBuffer(nil)
	//if _, err := io.Copy(buf, file); err != nil {
	//	http.Error(w, err.Error(), http.StatusInternalServerError)
	//	return
	//}
	//
	//log.Println(fileName)
	//
	//result := persistence.AddImage(fileName, buf.Bytes())
	//
	//if !result {
	//	http.Error(w, "{errorText: 'saving image has failed'}", http.StatusBadRequest)
	//	return
	//}
	//
	//fmt.Fprintf(w, "Upload succeeded")
	//var response = model.ResponseMessage{Message: "Uploaded: " + fileName}
	//responseJson, err := json.Marshal(response)
	//
	//

}

func readUploadedFile(header *multipart.FileHeader) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, fmt.Errorf("cannot open part: %w", err)
	}

	data, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil {
		return nil, fmt.Errorf("cannot read part: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("cannot close part: %w", closeErr)
	}
	return data, nil
}

func checkValidExtension(name string) bool {
	switch strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".") {
	case "png", "apng", "jpg", "jpeg", "jfif", "gif", "webp":
		return true
	default:
		return false
	}
}
