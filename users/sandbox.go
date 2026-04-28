package users

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func isPathOutsideBase(rel string) bool {
	parentPrefix := ".." + string(os.PathSeparator)
	return rel == ".." || strings.HasPrefix(rel, parentPrefix)
}

// SanitizePath 清理路径，防止路径遍历攻击
func SanitizePath(userHomeDir, requestedPath string) (string, error) {
	// 规范化请求路径
	sanitizedPath := filepath.Clean(requestedPath)

	// 构建完整路径
	fullPath := filepath.Join(userHomeDir, sanitizedPath)

	// 确保路径在用户主目录内
	rel, err := filepath.Rel(userHomeDir, fullPath)
	if err != nil {
		return "", errors.New("invalid path")
	}

	// 检查是否包含 ../，如果有则表示路径超出了用户主目录
	if isPathOutsideBase(rel) {
		return "", errors.New("access denied: path traversal attempt")
	}

	return fullPath, nil
}

// GetRelativePath 获取相对于用户主目录的路径
func GetRelativePath(userHomeDir, fullPath string) (string, error) {
	rel, err := filepath.Rel(userHomeDir, fullPath)
	if err != nil {
		return "", err
	}

	// 确保路径在用户主目录内
	if isPathOutsideBase(rel) {
		return "", errors.New("access denied: path outside user directory")
	}

	return rel, nil
}

// ValidateLeafName 校验只包含单一文件名的路径片段。
func ValidateLeafName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New("name is required")
	}

	baseName := filepath.Base(trimmed)
	if baseName != trimmed || trimmed == "." || trimmed == ".." {
		return "", errors.New("invalid name")
	}

	if strings.ContainsRune(trimmed, '/') || strings.ContainsRune(trimmed, '\\') {
		return "", errors.New("invalid name")
	}

	return trimmed, nil
}
