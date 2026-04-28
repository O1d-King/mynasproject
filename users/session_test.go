package users

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtractTokenFromRequestPrefersCookie(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	request.Header.Set("Authorization", "Bearer header-token")
	request.AddCookie(&http.Cookie{
		Name:  getSessionCookieName(),
		Value: "cookie-token",
	})

	if token := extractTokenFromRequest(request); token != "cookie-token" {
		t.Fatalf("extractTokenFromRequest() = %q, want %q", token, "cookie-token")
	}
}

func TestSetAndClearSessionCookie(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)

	SetSessionCookie(recorder, request, "session-token", int((2 * time.Hour).Seconds()))

	response := recorder.Result()
	cookies := response.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	if !cookies[0].HttpOnly {
		t.Fatal("session cookie should be HttpOnly")
	}
	if cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie SameSite = %v, want %v", cookies[0].SameSite, http.SameSiteStrictMode)
	}
	if cookies[0].Value != "session-token" {
		t.Fatalf("cookie value = %q, want %q", cookies[0].Value, "session-token")
	}

	recorder = httptest.NewRecorder()
	ClearSessionCookie(recorder, request)
	response = recorder.Result()
	cookies = response.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie after clear, got %d", len(cookies))
	}
	if cookies[0].MaxAge != -1 {
		t.Fatalf("cleared cookie MaxAge = %d, want -1", cookies[0].MaxAge)
	}
	if cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cleared cookie SameSite = %v, want %v", cookies[0].SameSite, http.SameSiteStrictMode)
	}
}

func TestAuthMiddlewareAcceptsSessionCookie(t *testing.T) {
	originalUsersMap := usersMap
	originalStore := metadataStore
	metadataStore = nil
	usersMap = map[string]*User{
		"alice": {
			Username: "alice",
			Password: "legacy-pass",
			HomeDir:  "storage/alice",
		},
	}
	defer func() {
		usersMap = originalUsersMap
		metadataStore = originalStore
	}()

	token, err := GenerateToken("alice")
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	request.AddCookie(&http.Cookie{
		Name:  getSessionCookieName(),
		Value: token,
	})

	recorder := httptest.NewRecorder()
	handler := AuthMiddleware(func(w http.ResponseWriter, r *http.Request) {
		user, ok := r.Context().Value(UserKey).(*User)
		if !ok {
			t.Fatal("user missing from request context")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(user.Username))
	})

	handler(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("AuthMiddleware() status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if body := recorder.Body.String(); body != "alice" {
		t.Fatalf("AuthMiddleware() body = %q, want %q", body, "alice")
	}
}
