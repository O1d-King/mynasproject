package users

import (
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const defaultJWTSecret = "your-secret-key-change-in-production"

// JWT密钥（优先从环境变量读取）
var jwtSecret = loadJWTSecret()

// Claims JWT声明结构体
type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func loadJWTSecret() []byte {
	if secret := os.Getenv("NAS_JWT_SECRET"); secret != "" {
		return []byte(secret)
	}
	return []byte(defaultJWTSecret)
}

// HashPassword 使用 bcrypt 哈希密码
func HashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashedPassword), nil
}

// CheckPassword 验证密码是否正确
func CheckPassword(hashedPassword, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password)); err == nil {
		return nil
	} else if !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		// 兼容旧版明文密码，便于平滑迁移已有用户数据。
		if hashedPassword == password {
			return nil
		}
		return err
	}

	if hashedPassword != password {
		return errors.New("password mismatch")
	}
	return nil
}

// PasswordNeedsUpgrade 判断密码是否仍是旧版明文格式。
func PasswordNeedsUpgrade(hashedPassword string) bool {
	_, err := bcrypt.Cost([]byte(hashedPassword))
	return err != nil
}

// GenerateToken 生成JWT令牌
func GenerateToken(username string) (string, error) {
	return GenerateTokenWithTTL(username, getDefaultSessionTTL())
}

// GenerateTokenWithTTL 使用指定时长生成 JWT 令牌。
func GenerateTokenWithTTL(username string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = getDefaultSessionTTL()
	}
	issuedAt := time.Now()
	expirationTime := issuedAt.Add(ttl)

	// 创建声明
	claims := &Claims{
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			Subject:   username,
		},
	}

	// 创建令牌
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// 签名令牌
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

func getDurationFromEnv(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
	}
	return fallback
}

func getDefaultSessionTTL() time.Duration {
	return getDurationFromEnv("NAS_SESSION_TTL_SECONDS", 24*time.Hour)
}

func getRememberMeSessionTTL() time.Duration {
	return getDurationFromEnv("NAS_REMEMBER_ME_TTL_SECONDS", 30*24*time.Hour)
}

// ValidateToken 验证JWT令牌
func ValidateToken(tokenString string) (*Claims, error) {
	// 解析令牌
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}
