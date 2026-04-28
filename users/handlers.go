package users

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// 注册请求结构体
type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// 登录请求结构体
type LoginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	RememberMe bool   `json:"remember_me"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// 响应结构体
type Response struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type UserResponse struct {
	Username         string    `json:"username"`
	SessionExpiresAt time.Time `json:"session_expires_at,omitempty"`
}

// RegisterHandler 处理用户注册
func RegisterHandler(w http.ResponseWriter, r *http.Request) {
	AddCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		SendErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !EnsureAllowedOrigin(w, r) {
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		SendErrorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		SendErrorResponse(w, http.StatusBadRequest, "Username and password are required")
		return
	}
	if !checkAuthRateLimit(w, r, req.Username) {
		return
	}
	if len(req.Username) < 3 || len(req.Username) > 20 {
		SendErrorResponse(w, http.StatusBadRequest, "Username must be between 3 and 20 characters")
		return
	}
	if len(req.Password) < 8 {
		SendErrorResponse(w, http.StatusBadRequest, "Password must be at least 8 characters")
		return
	}

	hashedPassword, err := HashPassword(req.Password)
	if err != nil {
		SendErrorResponse(w, http.StatusInternalServerError, "Failed to hash password")
		return
	}

	user, err := CreateUser(req.Username, hashedPassword)
	if err != nil {
		SendErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}

	sessionTTL := getDefaultSessionTTL()
	token, err := GenerateTokenWithTTL(user.Username, sessionTTL)
	if err != nil {
		SendErrorResponse(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}
	SetSessionCookie(w, r, token, int(sessionTTL.Seconds()))

	SendSuccessResponse(w, map[string]interface{}{
		"user": UserResponse{
			Username:         user.Username,
			SessionExpiresAt: time.Now().Add(sessionTTL),
		},
	})
}

// LoginHandler 处理用户登录
func LoginHandler(w http.ResponseWriter, r *http.Request) {
	AddCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		SendErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !EnsureAllowedOrigin(w, r) {
		return
	}

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		SendErrorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		SendErrorResponse(w, http.StatusBadRequest, "Username and password are required")
		return
	}
	if !checkAuthRateLimit(w, r, req.Username) {
		return
	}

	user, err := GetUserByUsername(req.Username)
	if err != nil {
		SendErrorResponse(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}

	if err := CheckPassword(user.Password, req.Password); err != nil {
		SendErrorResponse(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}

	if PasswordNeedsUpgrade(user.Password) {
		hashedPassword, err := HashPassword(req.Password)
		if err != nil {
			SendErrorResponse(w, http.StatusInternalServerError, "Failed to upgrade password")
			return
		}
		if err := UpdateUserPassword(user.Username, hashedPassword); err != nil {
			SendErrorResponse(w, http.StatusInternalServerError, "Failed to upgrade password")
			return
		}
	}

	sessionTTL := getDefaultSessionTTL()
	if req.RememberMe {
		sessionTTL = getRememberMeSessionTTL()
	}

	token, err := GenerateTokenWithTTL(user.Username, sessionTTL)
	if err != nil {
		SendErrorResponse(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}
	SetSessionCookie(w, r, token, int(sessionTTL.Seconds()))

	SendSuccessResponse(w, map[string]interface{}{
		"user": UserResponse{
			Username:         user.Username,
			SessionExpiresAt: time.Now().Add(sessionTTL),
		},
	})
}

// LogoutHandler 清除当前登录会话
func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	AddCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		SendErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !EnsureAllowedOrigin(w, r) {
		return
	}

	ClearSessionCookie(w, r)
	SendSuccessResponse(w, map[string]interface{}{
		"user": nil,
	})
}

// CurrentUserHandler 返回当前登录用户
func CurrentUserHandler(w http.ResponseWriter, r *http.Request) {
	AddCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodGet {
		SendErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user, ok := r.Context().Value(UserKey).(*User)
	if !ok {
		SendErrorResponse(w, http.StatusUnauthorized, "Authentication is required")
		return
	}
	claims, _ := r.Context().Value(ClaimsKey).(*Claims)
	userResponse := UserResponse{Username: user.Username}
	if claims != nil && claims.ExpiresAt != nil {
		userResponse.SessionExpiresAt = claims.ExpiresAt.Time
	}

	SendSuccessResponse(w, map[string]interface{}{
		"user": userResponse,
	})
}

// ChangePasswordHandler 修改当前用户密码
func ChangePasswordHandler(w http.ResponseWriter, r *http.Request) {
	AddCORSHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		SendErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !EnsureAllowedOrigin(w, r) {
		return
	}

	user, ok := r.Context().Value(UserKey).(*User)
	if !ok {
		SendErrorResponse(w, http.StatusUnauthorized, "Authentication is required")
		return
	}

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		SendErrorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		SendErrorResponse(w, http.StatusBadRequest, "Current password and new password are required")
		return
	}
	if len(req.NewPassword) < 8 {
		SendErrorResponse(w, http.StatusBadRequest, "New password must be at least 8 characters")
		return
	}
	if req.CurrentPassword == req.NewPassword {
		SendErrorResponse(w, http.StatusBadRequest, "New password must be different from current password")
		return
	}
	if err := CheckPassword(user.Password, req.CurrentPassword); err != nil {
		SendErrorResponse(w, http.StatusUnauthorized, "Current password is incorrect")
		return
	}

	hashedPassword, err := HashPassword(req.NewPassword)
	if err != nil {
		SendErrorResponse(w, http.StatusInternalServerError, "Failed to hash password")
		return
	}
	if err := UpdateUserPassword(user.Username, hashedPassword); err != nil {
		SendErrorResponse(w, http.StatusInternalServerError, "Failed to update password")
		return
	}

	SendSuccessResponse(w, map[string]interface{}{
		"message": "Password updated successfully",
	})
}

// 上下文键
type contextKey string

// UserKey 用户上下文键（导出）
const UserKey contextKey = "user"

// ClaimsKey JWT claims 上下文键（导出）
const ClaimsKey contextKey = "claims"

// AuthMiddleware JWT认证中间件
func AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		AddCORSHeaders(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		tokenString := extractTokenFromRequest(r)
		if tokenString == "" {
			SendErrorResponse(w, http.StatusUnauthorized, "Authentication is required")
			return
		}

		claims, err := ValidateToken(tokenString)
		if err != nil {
			SendErrorResponse(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}

		user, err := GetUserByUsername(claims.Username)
		if err != nil {
			SendErrorResponse(w, http.StatusUnauthorized, "User not found")
			return
		}

		ctx := r.Context()
		ctx = context.WithValue(ctx, UserKey, user)
		ctx = context.WithValue(ctx, ClaimsKey, claims)
		r = r.WithContext(ctx)

		next(w, r)
	}
}

func sendSuccessResponse(w http.ResponseWriter, data interface{}) {
	response := Response{Success: true, Message: "Operation successful", Data: data}
	sendJSONResponse(w, http.StatusOK, response)
}

func sendErrorResponse(w http.ResponseWriter, statusCode int, message string) {
	response := Response{Success: false, Message: message}
	sendJSONResponse(w, statusCode, response)
}

func sendJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}
