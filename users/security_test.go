package users

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestValidateSecurityConfigRequiresSecret(t *testing.T) {
	original := os.Getenv("NAS_JWT_SECRET")
	defer os.Setenv("NAS_JWT_SECRET", original)

	_ = os.Unsetenv("NAS_JWT_SECRET")
	if err := ValidateSecurityConfig(); err == nil {
		t.Fatal("ValidateSecurityConfig() should reject empty secret")
	}

	if err := os.Setenv("NAS_JWT_SECRET", defaultJWTSecret); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	if err := ValidateSecurityConfig(); err == nil {
		t.Fatal("ValidateSecurityConfig() should reject default secret")
	}

	if err := os.Setenv("NAS_JWT_SECRET", "test-secret-123456789"); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	if err := ValidateSecurityConfig(); err != nil {
		t.Fatalf("ValidateSecurityConfig() unexpected error = %v", err)
	}
}

func TestEnsureAllowedOrigin(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	request.Host = "localhost:8888"
	request.Header.Set("Origin", "http://malicious.example")
	response := httptest.NewRecorder()

	if EnsureAllowedOrigin(response, request) {
		t.Fatal("EnsureAllowedOrigin() should reject unexpected origin")
	}
	if response.Code != http.StatusForbidden {
		t.Fatalf("EnsureAllowedOrigin() status = %d, want %d", response.Code, http.StatusForbidden)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/upload", nil)
	request.Host = "localhost:8888"
	request.Header.Set("Origin", "http://localhost:5173")
	response = httptest.NewRecorder()
	if !EnsureAllowedOrigin(response, request) {
		t.Fatal("EnsureAllowedOrigin() should allow configured origin")
	}
}

func TestAddCORSHeadersAddsSecurityHeaders(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	request.Host = "localhost:8888"
	request.Header.Set("Origin", "http://localhost:5173")
	response := httptest.NewRecorder()

	AddCORSHeaders(response, request)

	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want localhost origin", got)
	}
	if got := response.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := response.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q, want DENY", got)
	}
}

func TestRegisterHandlerRejectsDisallowedOrigin(t *testing.T) {
	body, _ := json.Marshal(RegisterRequest{Username: "alice", Password: "password123"})
	request := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
	request.Host = "localhost:8888"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://malicious.example")
	response := httptest.NewRecorder()

	RegisterHandler(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("RegisterHandler() status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestLoginHandlerRateLimit(t *testing.T) {
	originalUsersMap := usersMap
	usersMap = map[string]*User{
		"alice": {Username: "alice", Password: "wrong-hash", HomeDir: "storage/alice"},
	}
	defer func() { usersMap = originalUsersMap }()

	originalLimiter := authRateLimiter
	authRateLimiter = newInMemoryRateLimiter(1, 5, 10)
	defer func() { authRateLimiter = originalLimiter }()

	body, _ := json.Marshal(LoginRequest{Username: "alice", Password: "wrongpass"})
	request1 := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	request1.Host = "localhost:8888"
	request1.Header.Set("Content-Type", "application/json")
	request1.Header.Set("Origin", "http://localhost:5173")
	request1.RemoteAddr = "127.0.0.1:1234"
	response1 := httptest.NewRecorder()
	LoginHandler(response1, request1)
	if response1.Code != http.StatusUnauthorized {
		t.Fatalf("first LoginHandler() status = %d, want %d", response1.Code, http.StatusUnauthorized)
	}

	body, _ = json.Marshal(LoginRequest{Username: "alice", Password: "wrongpass"})
	request2 := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	request2.Host = "localhost:8888"
	request2.Header.Set("Content-Type", "application/json")
	request2.Header.Set("Origin", "http://localhost:5173")
	request2.RemoteAddr = "127.0.0.1:1234"
	response2 := httptest.NewRecorder()
	LoginHandler(response2, request2)
	if response2.Code != http.StatusTooManyRequests {
		t.Fatalf("second LoginHandler() status = %d, want %d", response2.Code, http.StatusTooManyRequests)
	}
}
