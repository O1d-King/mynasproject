package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"nas/users"
)

type successEnvelope struct {
	Success bool                   `json:"success"`
	Message string                 `json:"message"`
	Data    map[string]interface{} `json:"data"`
}

func setupFileIntegrationTest(t *testing.T) (*users.User, *http.Cookie) {
	t.Helper()

	baseDir := t.TempDir()
	storage := filepath.Join(baseDir, "storage")
	usersJSON := filepath.Join(baseDir, "users.json")
	dbPath := filepath.Join(baseDir, "data", "nas.db")

	for _, kv := range []struct{ key, value string }{
		{"NAS_STORAGE_ROOT", storage},
		{"NAS_USERS_FILE", usersJSON},
		{"NAS_DB_PATH", dbPath},
		{"NAS_ALLOWED_ORIGINS", "http://localhost:5173"},
		{"NAS_COOKIE_SECURE", "false"},
		{"NAS_SESSION_COOKIE", "nas_session"},
	} {
		old := os.Getenv(kv.key)
		if err := os.Setenv(kv.key, kv.value); err != nil {
			t.Fatalf("Setenv(%s) error = %v", kv.key, err)
		}
		t.Cleanup(func() { _ = os.Setenv(kv.key, old) })
	}

	if store := users.MetadataStore(); store != nil {
		_ = store.Close()
	}
	if err := users.InitUsers(); err != nil {
		t.Fatalf("InitUsers() error = %v", err)
	}
	t.Cleanup(func() {
		if store := users.MetadataStore(); store != nil {
			_ = store.Close()
		}
	})

	hashed, err := users.HashPassword("password123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	user, err := users.CreateUser("alice", hashed)
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if err := os.MkdirAll(user.HomeDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if store := users.MetadataStore(); store != nil {
		if err := store.ImportUserTreeFromAdapter(context.Background(), user.ID, user.HomeDir, storageAdapter); err != nil {
			t.Fatalf("ImportUserTreeFromAdapter() error = %v", err)
		}
	}

	token, err := users.GenerateToken(user.Username)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}
	cookie := &http.Cookie{Name: "nas_session", Value: token}
	return user, cookie
}

func newAuthedRequest(method, target string, body *bytes.Buffer, contentType string, cookie *http.Cookie) *http.Request {
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader(body.Bytes())
	}
	request := httptest.NewRequest(method, target, reader)
	request.Host = "localhost:8888"
	request.Header.Set("Origin", "http://localhost:5173")
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	return request
}

func decodeSuccessEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) successEnvelope {
	t.Helper()
	var response successEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("Unmarshal() error = %v, body=%s", err, recorder.Body.String())
	}
	return response
}

func TestFileHandlersHappyPath(t *testing.T) {
	_, cookie := setupFileIntegrationTest(t)

	mkdirBody := &bytes.Buffer{}
	mkdirWriter := multipart.NewWriter(mkdirBody)
	if err := mkdirWriter.WriteField("path", "."); err != nil {
		t.Fatalf("WriteField(path) error = %v", err)
	}
	if err := mkdirWriter.WriteField("name", "docs"); err != nil {
		t.Fatalf("WriteField(name) error = %v", err)
	}
	if err := mkdirWriter.Close(); err != nil {
		t.Fatalf("mkdirWriter.Close() error = %v", err)
	}
	mkdirReq := newAuthedRequest(http.MethodPost, "/api/mkdir", mkdirBody, mkdirWriter.FormDataContentType(), cookie)
	mkdirResp := httptest.NewRecorder()
	users.AuthMiddleware(handleMkdir)(mkdirResp, mkdirReq)
	if mkdirResp.Code != http.StatusOK {
		t.Fatalf("handleMkdir() status = %d, want %d, body=%s", mkdirResp.Code, http.StatusOK, mkdirResp.Body.String())
	}

	uploadBody := &bytes.Buffer{}
	uploadWriter := multipart.NewWriter(uploadBody)
	part, err := uploadWriter.CreateFormFile("file", "notes.txt")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write([]byte("hello nas")); err != nil {
		t.Fatalf("part.Write() error = %v", err)
	}
	if err := uploadWriter.WriteField("path", "docs"); err != nil {
		t.Fatalf("WriteField(path) error = %v", err)
	}
	if err := uploadWriter.Close(); err != nil {
		t.Fatalf("uploadWriter.Close() error = %v", err)
	}
	uploadReq := newAuthedRequest(http.MethodPost, "/api/upload", uploadBody, uploadWriter.FormDataContentType(), cookie)
	uploadResp := httptest.NewRecorder()
	users.AuthMiddleware(handleUpload)(uploadResp, uploadReq)
	if uploadResp.Code != http.StatusOK {
		t.Fatalf("handleUpload() status = %d, want %d, body=%s", uploadResp.Code, http.StatusOK, uploadResp.Body.String())
	}
	uploadEnvelope := decodeSuccessEnvelope(t, uploadResp)
	if got := uploadEnvelope.Data["path"]; got != "docs/notes.txt" {
		t.Fatalf("uploaded path = %#v, want %q", got, "docs/notes.txt")
	}

	filesReq := newAuthedRequest(http.MethodGet, "/api/files?path=docs&search=notes", nil, "", cookie)
	filesResp := httptest.NewRecorder()
	users.AuthMiddleware(handleFiles)(filesResp, filesReq)
	if filesResp.Code != http.StatusOK {
		t.Fatalf("handleFiles() status = %d, want %d, body=%s", filesResp.Code, http.StatusOK, filesResp.Body.String())
	}
	var listResponse FileListResponse
	if err := json.Unmarshal(filesResp.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("list Unmarshal() error = %v, body=%s", err, filesResp.Body.String())
	}
	if listResponse.Total != 1 || len(listResponse.Items) != 1 || listResponse.Items[0].Name != "notes.txt" {
		t.Fatalf("unexpected file list response: %#v", listResponse)
	}

	downloadReq := newAuthedRequest(http.MethodGet, "/api/download?file=docs/notes.txt", nil, "", cookie)
	downloadResp := httptest.NewRecorder()
	users.AuthMiddleware(handleDownload)(downloadResp, downloadReq)
	if downloadResp.Code != http.StatusOK {
		t.Fatalf("handleDownload() status = %d, want %d, body=%s", downloadResp.Code, http.StatusOK, downloadResp.Body.String())
	}
	if got := downloadResp.Body.String(); got != "hello nas" {
		t.Fatalf("download body = %q, want %q", got, "hello nas")
	}

	previewReq := newAuthedRequest(http.MethodGet, "/api/preview?file=docs/notes.txt", nil, "", cookie)
	previewResp := httptest.NewRecorder()
	users.AuthMiddleware(handlePreview)(previewResp, previewReq)
	if previewResp.Code != http.StatusOK {
		t.Fatalf("handlePreview() status = %d, want %d, body=%s", previewResp.Code, http.StatusOK, previewResp.Body.String())
	}
	if got := previewResp.Body.String(); got != "hello nas" {
		t.Fatalf("preview body = %q, want %q", got, "hello nas")
	}

	renameBody := &bytes.Buffer{}
	renameWriter := multipart.NewWriter(renameBody)
	if err := renameWriter.WriteField("old_path", "docs/notes.txt"); err != nil {
		t.Fatalf("WriteField(old_path) error = %v", err)
	}
	if err := renameWriter.WriteField("new_name", "renamed.txt"); err != nil {
		t.Fatalf("WriteField(new_name) error = %v", err)
	}
	if err := renameWriter.Close(); err != nil {
		t.Fatalf("renameWriter.Close() error = %v", err)
	}
	renameReq := newAuthedRequest(http.MethodPost, "/api/rename", renameBody, renameWriter.FormDataContentType(), cookie)
	renameResp := httptest.NewRecorder()
	users.AuthMiddleware(handleRename)(renameResp, renameReq)
	if renameResp.Code != http.StatusOK {
		t.Fatalf("handleRename() status = %d, want %d, body=%s", renameResp.Code, http.StatusOK, renameResp.Body.String())
	}

	deletedBody := &bytes.Buffer{}
	deleteWriter := multipart.NewWriter(deletedBody)
	if err := deleteWriter.WriteField("file", "docs/renamed.txt"); err != nil {
		t.Fatalf("WriteField(file) error = %v", err)
	}
	if err := deleteWriter.Close(); err != nil {
		t.Fatalf("deleteWriter.Close() error = %v", err)
	}
	deleteReq := newAuthedRequest(http.MethodPost, "/api/delete", deletedBody, deleteWriter.FormDataContentType(), cookie)
	deleteResp := httptest.NewRecorder()
	users.AuthMiddleware(handleDelete)(deleteResp, deleteReq)
	if deleteResp.Code != http.StatusOK {
		t.Fatalf("handleDelete() status = %d, want %d, body=%s", deleteResp.Code, http.StatusOK, deleteResp.Body.String())
	}
	deleteEnvelope := decodeSuccessEnvelope(t, deleteResp)
	if got := deleteEnvelope.Data["trashed"]; got != true {
		t.Fatalf("delete trashed flag = %#v, want true", got)
	}
}

func TestFileHandlersRejectInvalidCases(t *testing.T) {
	user, cookie := setupFileIntegrationTest(t)

	if err := os.WriteFile(filepath.Join(user.HomeDir, "archive.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatalf("WriteFile(archive.zip) error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(user.HomeDir, "folder"), 0o755); err != nil {
		t.Fatalf("MkdirAll(folder) error = %v", err)
	}
	if store := users.MetadataStore(); store != nil {
		if err := store.ImportUserTreeFromAdapter(context.Background(), user.ID, user.HomeDir, storageAdapter); err != nil {
			t.Fatalf("ImportUserTreeFromAdapter() error = %v", err)
		}
	}

	missingParamReq := newAuthedRequest(http.MethodGet, "/api/download", nil, "", cookie)
	missingParamResp := httptest.NewRecorder()
	users.AuthMiddleware(handleDownload)(missingParamResp, missingParamReq)
	if missingParamResp.Code != http.StatusBadRequest {
		t.Fatalf("missing param download status = %d, want %d", missingParamResp.Code, http.StatusBadRequest)
	}

	dirDownloadReq := newAuthedRequest(http.MethodGet, "/api/download?file=folder", nil, "", cookie)
	dirDownloadResp := httptest.NewRecorder()
	users.AuthMiddleware(handleDownload)(dirDownloadResp, dirDownloadReq)
	if dirDownloadResp.Code != http.StatusBadRequest {
		t.Fatalf("directory download status = %d, want %d", dirDownloadResp.Code, http.StatusBadRequest)
	}

	badPreviewReq := newAuthedRequest(http.MethodGet, "/api/preview?file=archive.zip", nil, "", cookie)
	badPreviewResp := httptest.NewRecorder()
	users.AuthMiddleware(handlePreview)(badPreviewResp, badPreviewReq)
	if badPreviewResp.Code != http.StatusBadRequest {
		t.Fatalf("unsupported preview status = %d, want %d", badPreviewResp.Code, http.StatusBadRequest)
	}

	blockedReq := newAuthedRequest(http.MethodGet, "/api/files?path=../secret", nil, "", cookie)
	blockedResp := httptest.NewRecorder()
	users.AuthMiddleware(handleFiles)(blockedResp, blockedReq)
	if blockedResp.Code != http.StatusForbidden {
		t.Fatalf("blocked files status = %d, want %d", blockedResp.Code, http.StatusForbidden)
	}
}
