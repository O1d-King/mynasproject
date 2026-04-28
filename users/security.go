package users

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
)

var defaultAllowedOrigins = map[string]struct{}{
	"http://localhost:5173":  {},
	"http://127.0.0.1:5173":  {},
	"http://localhost:4173":  {},
	"http://127.0.0.1:4173":  {},
	"https://localhost:5173": {},
	"https://127.0.0.1:5173": {},
	"https://localhost:4173": {},
	"https://127.0.0.1:4173": {},
}

// ValidateSecurityConfig ensures security-sensitive configuration is safe for runtime use.
func ValidateSecurityConfig() error {
	secret := strings.TrimSpace(os.Getenv("NAS_JWT_SECRET"))
	if secret == "" || secret == defaultJWTSecret {
		return errors.New("NAS_JWT_SECRET must be set to a strong non-default value before starting the server")
	}
	return nil
}

// AddCORSHeaders adds strict CORS + baseline browser hardening headers.
func AddCORSHeaders(w http.ResponseWriter, r *http.Request) {
	addSecurityHeaders(w)
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && isAllowedOrigin(r, origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Add("Vary", "Origin")
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token")
}

func addSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
}

// EnsureAllowedOrigin validates browser-provided Origin / Referer headers for unsafe requests.
func EnsureAllowedOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r == nil {
		return true
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}

	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if isAllowedOrigin(r, origin) {
			return true
		}
		SendErrorResponse(w, http.StatusForbidden, "Request origin is not allowed")
		return false
	}

	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		refererURL, err := url.Parse(referer)
		if err == nil {
			refererOrigin := refererURL.Scheme + "://" + refererURL.Host
			if isAllowedOrigin(r, refererOrigin) {
				return true
			}
		}
		SendErrorResponse(w, http.StatusForbidden, "Request origin is not allowed")
		return false
	}

	if _, err := r.Cookie(getSessionCookieName()); err == nil {
		SendErrorResponse(w, http.StatusForbidden, "Origin or Referer header is required")
		return false
	}
	return true
}

func isAllowedOrigin(r *http.Request, origin string) bool {
	originURL, err := url.Parse(origin)
	if err != nil || originURL.Scheme == "" || originURL.Host == "" {
		return false
	}

	if _, ok := defaultAllowedOrigins[origin]; ok {
		return true
	}

	if requestHost := strings.TrimSpace(r.Host); requestHost != "" {
		requestURLHost := requestHost
		if parsedRequestHost, _, err := strings.Cut(requestHost, ":"); err && parsedRequestHost != "" {
			requestURLHost = parsedRequestHost
		}
		if strings.EqualFold(originURL.Hostname(), requestURLHost) {
			return true
		}
	}

	allowedOrigins := strings.Split(strings.TrimSpace(os.Getenv("NAS_ALLOWED_ORIGINS")), ",")
	for _, allowedOrigin := range allowedOrigins {
		if strings.EqualFold(strings.TrimSpace(allowedOrigin), origin) {
			return true
		}
	}
	return false
}

// Exported wrappers for shared response helpers.
func SendSuccessResponse(w http.ResponseWriter, data interface{}) {
	sendSuccessResponse(w, data)
}

func SendErrorResponse(w http.ResponseWriter, statusCode int, message string) {
	sendErrorResponse(w, statusCode, message)
}

func SendJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	sendJSONResponse(w, statusCode, data)
}
