package main

import (
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nas/users"
)

const (
	defaultMaxUploadBytes int64 = 256 << 20 // 256 MiB
	multipartMemoryBytes  int64 = 32 << 20  // 32 MiB in-memory buffer before temp files
)

func getMaxUploadBytes() int64 {
	if raw := strings.TrimSpace(os.Getenv("NAS_MAX_UPLOAD_BYTES")); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return defaultMaxUploadBytes
}

func prepareHandler(w http.ResponseWriter, r *http.Request, method string, requireOriginCheck bool) bool {
	users.AddCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return false
	}
	if r.Method != method {
		users.SendErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return false
	}
	if requireOriginCheck && !users.EnsureAllowedOrigin(w, r) {
		return false
	}
	return true
}

func currentUserFromContext(w http.ResponseWriter, r *http.Request) (*users.User, bool) {
	user, ok := r.Context().Value(users.UserKey).(*users.User)
	if !ok {
		users.SendErrorResponse(w, http.StatusUnauthorized, "Authentication is required")
		return nil, false
	}
	return user, true
}

func parseMultipartFormWithLimit(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, getMaxUploadBytes())
	if err := r.ParseMultipartForm(multipartMemoryBytes); err != nil {
		users.SendErrorResponse(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("Request body exceeds upload limit (%d bytes)", getMaxUploadBytes()))
		return false
	}
	return true
}

func setAttachmentHeaders(w http.ResponseWriter, fileName string, contentType string, size int64) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", buildAttachmentDisposition(fileName))
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
}

func buildAttachmentDisposition(fileName string) string {
	baseName := filepath.Base(fileName)
	safeASCII := strings.NewReplacer("\\", "_", "\"", "_").Replace(baseName)
	encoded := url.PathEscape(baseName)
	return fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", safeASCII, encoded)
}

func previewContentType(fileName string) (string, bool) {
	ext := strings.ToLower(filepath.Ext(fileName))
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".png":
		return "image/png", true
	case ".gif":
		return "image/gif", true
	case ".webp":
		return "image/webp", true
	case ".txt", ".md", ".json", ".js", ".css", ".html", ".xml", ".log":
		return "text/plain; charset=utf-8", true
	default:
		if guessed := mime.TypeByExtension(ext); guessed != "" {
			if strings.HasPrefix(guessed, "image/") || strings.HasPrefix(guessed, "text/") || guessed == "application/json" || guessed == "application/javascript" {
				return guessed, true
			}
		}
		return "", false
	}
}
