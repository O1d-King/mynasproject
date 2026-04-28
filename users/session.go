package users

import (
	"net/http"
	"os"
	"strings"
)

const (
	defaultSessionCookieName = "nas_session"
)

func getSessionCookieName() string {
	if cookieName := os.Getenv("NAS_SESSION_COOKIE"); cookieName != "" {
		return cookieName
	}
	return defaultSessionCookieName
}

func shouldUseSecureCookie(r *http.Request) bool {
	if strings.EqualFold(os.Getenv("NAS_COOKIE_SECURE"), "true") {
		return true
	}
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// SetSessionCookie writes the HttpOnly session cookie for the current user.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, ttlSeconds int) {
	if ttlSeconds <= 0 {
		ttlSeconds = int(getDefaultSessionTTL().Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name:     getSessionCookieName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   shouldUseSecureCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   ttlSeconds,
	})
}

// ClearSessionCookie removes the active session cookie.
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     getSessionCookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   shouldUseSecureCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

func extractTokenFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie(getSessionCookieName()); err == nil && cookie.Value != "" {
		return cookie.Value
	}

	tokenString := r.Header.Get("Authorization")
	if strings.HasPrefix(tokenString, "Bearer ") {
		return strings.TrimPrefix(tokenString, "Bearer ")
	}

	return tokenString
}
