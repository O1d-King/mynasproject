package users

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rateWindow struct {
	count     int
	resetAt   time.Time
	blockedAt time.Time
}

type inMemoryRateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rateWindow
	limit   int
	window  time.Duration
	block   time.Duration
}

func newInMemoryRateLimiter(limit int, window, block time.Duration) *inMemoryRateLimiter {
	return &inMemoryRateLimiter{
		entries: make(map[string]*rateWindow),
		limit:   limit,
		window:  window,
		block:   block,
	}
}

func (l *inMemoryRateLimiter) Allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry, ok := l.entries[key]
	if !ok || now.After(entry.resetAt) {
		entry = &rateWindow{count: 0, resetAt: now.Add(l.window)}
		l.entries[key] = entry
	}

	if !entry.blockedAt.IsZero() && now.Before(entry.blockedAt) {
		return false, time.Until(entry.blockedAt)
	}
	if !entry.blockedAt.IsZero() && !now.Before(entry.blockedAt) {
		entry.count = 0
		entry.blockedAt = time.Time{}
		entry.resetAt = now.Add(l.window)
	}

	entry.count++
	if entry.count > l.limit {
		entry.blockedAt = now.Add(l.block)
		return false, time.Until(entry.blockedAt)
	}
	return true, 0
}

var authRateLimiter = newInMemoryRateLimiter(10, 5*time.Minute, 15*time.Minute)

func authRateLimitKey(r *http.Request, username string) string {
	parts := []string{"auth"}
	parts = append(parts, clientIP(r))
	parts = append(parts, strings.ToLower(strings.TrimSpace(username)))
	return strings.Join(parts, "|")
}

func checkAuthRateLimit(w http.ResponseWriter, r *http.Request, username string) bool {
	allowed, retryAfter := authRateLimiter.Allow(authRateLimitKey(r, username), time.Now())
	if allowed {
		return true
	}
	if retryAfter > 0 {
		w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
	}
	SendErrorResponse(w, http.StatusTooManyRequests, "Too many authentication attempts. Please try again later.")
	return false
}

func formatRetryAfter(duration time.Duration) string {
	seconds := int(duration.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}

func clientIP(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}
