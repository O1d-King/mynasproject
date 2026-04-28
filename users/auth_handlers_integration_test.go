package users

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func setupAuthIntegrationTest(t *testing.T) string {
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

	if metadataStore != nil {
		_ = metadataStore.Close()
		metadataStore = nil
	}
	usersMap = make(map[string]*User)
	storageRoot = "./storage"
	usersFile = "./users.json"
	dbFile = "./data/nas.db"

	if err := InitUsers(); err != nil {
		t.Fatalf("InitUsers() error = %v", err)
	}
	t.Cleanup(func() {
		if metadataStore != nil {
			_ = metadataStore.Close()
			metadataStore = nil
		}
	})

	return storage
}

func authJSONRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("Marshal() error = %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Host = "localhost:8888"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://localhost:5173")
	return request
}

func TestAuthHandlersRegisterLoginSessionAndChangePassword(t *testing.T) {
	setupAuthIntegrationTest(t)

	registerReq := authJSONRequest(t, http.MethodPost, "/api/auth/register", RegisterRequest{Username: "alice", Password: "password123"})
	registerResp := httptest.NewRecorder()
	RegisterHandler(registerResp, registerReq)
	if registerResp.Code != http.StatusOK {
		t.Fatalf("RegisterHandler() status = %d, want %d, body=%s", registerResp.Code, http.StatusOK, registerResp.Body.String())
	}
	cookies := registerResp.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("RegisterHandler() should set session cookie")
	}

	duplicateReq := authJSONRequest(t, http.MethodPost, "/api/auth/register", RegisterRequest{Username: "alice", Password: "password123"})
	duplicateResp := httptest.NewRecorder()
	RegisterHandler(duplicateResp, duplicateReq)
	if duplicateResp.Code != http.StatusBadRequest {
		t.Fatalf("duplicate RegisterHandler() status = %d, want %d", duplicateResp.Code, http.StatusBadRequest)
	}

	loginReq := authJSONRequest(t, http.MethodPost, "/api/auth/login", LoginRequest{Username: "alice", Password: "password123"})
	loginResp := httptest.NewRecorder()
	LoginHandler(loginResp, loginReq)
	if loginResp.Code != http.StatusOK {
		t.Fatalf("LoginHandler() status = %d, want %d, body=%s", loginResp.Code, http.StatusOK, loginResp.Body.String())
	}
	loginCookies := loginResp.Result().Cookies()
	if len(loginCookies) == 0 {
		t.Fatal("LoginHandler() should set session cookie")
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Host = "localhost:8888"
	meReq.AddCookie(loginCookies[0])
	meResp := httptest.NewRecorder()
	AuthMiddleware(CurrentUserHandler)(meResp, meReq)
	if meResp.Code != http.StatusOK {
		t.Fatalf("CurrentUserHandler() status = %d, want %d, body=%s", meResp.Code, http.StatusOK, meResp.Body.String())
	}

	badLoginReq := authJSONRequest(t, http.MethodPost, "/api/auth/login", LoginRequest{Username: "alice", Password: "wrongpass"})
	badLoginResp := httptest.NewRecorder()
	LoginHandler(badLoginResp, badLoginReq)
	if badLoginResp.Code != http.StatusUnauthorized {
		t.Fatalf("bad LoginHandler() status = %d, want %d", badLoginResp.Code, http.StatusUnauthorized)
	}

	changeReq := authJSONRequest(t, http.MethodPost, "/api/auth/change-password", ChangePasswordRequest{CurrentPassword: "password123", NewPassword: "password456"})
	changeReq.AddCookie(loginCookies[0])
	changeResp := httptest.NewRecorder()
	AuthMiddleware(ChangePasswordHandler)(changeResp, changeReq)
	if changeResp.Code != http.StatusOK {
		t.Fatalf("ChangePasswordHandler() status = %d, want %d, body=%s", changeResp.Code, http.StatusOK, changeResp.Body.String())
	}

	oldPasswordReq := authJSONRequest(t, http.MethodPost, "/api/auth/login", LoginRequest{Username: "alice", Password: "password123"})
	oldPasswordResp := httptest.NewRecorder()
	LoginHandler(oldPasswordResp, oldPasswordReq)
	if oldPasswordResp.Code != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d, want %d", oldPasswordResp.Code, http.StatusUnauthorized)
	}

	newPasswordReq := authJSONRequest(t, http.MethodPost, "/api/auth/login", LoginRequest{Username: "alice", Password: "password456"})
	newPasswordResp := httptest.NewRecorder()
	LoginHandler(newPasswordResp, newPasswordReq)
	if newPasswordResp.Code != http.StatusOK {
		t.Fatalf("new password login status = %d, want %d, body=%s", newPasswordResp.Code, http.StatusOK, newPasswordResp.Body.String())
	}
}
