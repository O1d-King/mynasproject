package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBuildTrashRelativePathRejectsTrashPath(t *testing.T) {
	if _, err := buildTrashRelativePath(".trash/already", testTime()); err == nil {
		t.Fatal("buildTrashRelativePath() should reject trash path")
	}
}

func TestPreviewContentType(t *testing.T) {
	contentType, ok := previewContentType("demo.txt")
	if !ok {
		t.Fatal("previewContentType() should allow txt")
	}
	if contentType == "" {
		t.Fatal("previewContentType() returned empty content type")
	}
	if _, ok := previewContentType("archive.zip"); ok {
		t.Fatal("previewContentType() should reject zip")
	}
}

func TestPrepareHandlerRejectsWrongMethod(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/delete", nil)
	response := httptest.NewRecorder()
	ok := prepareHandler(response, request, http.MethodPost, false)
	if ok {
		t.Fatal("prepareHandler() should reject wrong method")
	}
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}

func TestGetMaxUploadBytes(t *testing.T) {
	original := os.Getenv("NAS_MAX_UPLOAD_BYTES")
	defer os.Setenv("NAS_MAX_UPLOAD_BYTES", original)

	_ = os.Unsetenv("NAS_MAX_UPLOAD_BYTES")
	if got := getMaxUploadBytes(); got != defaultMaxUploadBytes {
		t.Fatalf("default upload bytes = %d, want %d", got, defaultMaxUploadBytes)
	}

	if err := os.Setenv("NAS_MAX_UPLOAD_BYTES", "invalid"); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	if got := getMaxUploadBytes(); got != defaultMaxUploadBytes {
		t.Fatalf("invalid upload bytes fallback = %d, want %d", got, defaultMaxUploadBytes)
	}

	if err := os.Setenv("NAS_MAX_UPLOAD_BYTES", "1024"); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	if got := getMaxUploadBytes(); got != 1024 {
		t.Fatalf("configured upload bytes = %d, want %d", got, 1024)
	}
}

func TestParseMultipartFormWithLimitRejectsOversizedBody(t *testing.T) {
	original := os.Getenv("NAS_MAX_UPLOAD_BYTES")
	defer os.Setenv("NAS_MAX_UPLOAD_BYTES", original)
	if err := os.Setenv("NAS_MAX_UPLOAD_BYTES", "8"); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "demo.txt")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write([]byte("1234567890")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()

	if ok := parseMultipartFormWithLimit(response, request); ok {
		t.Fatal("parseMultipartFormWithLimit() should reject oversized body")
	}
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
	if !strings.Contains(response.Body.String(), "upload limit") {
		t.Fatalf("response body = %q, want upload limit message", response.Body.String())
	}
}

func TestCreateHTTPServerSetsTimeouts(t *testing.T) {
	mux := http.NewServeMux()
	server := createHTTPServer(":9999", mux)

	if server.Addr != ":9999" {
		t.Fatalf("server.Addr = %q, want %q", server.Addr, ":9999")
	}
	if server.Handler != mux {
		t.Fatal("server.Handler should use provided mux")
	}
	if server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.WriteTimeout <= 0 || server.IdleTimeout <= 0 {
		t.Fatalf("server timeouts should all be > 0: %#v", server)
	}
}

func testTime() time.Time {
	return time.Date(2026, 3, 31, 16, 0, 0, 0, time.UTC)
}
