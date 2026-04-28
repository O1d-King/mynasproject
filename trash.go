package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const trashRootName = ".trash"

func isTrashPath(relativePath string) bool {
	cleanPath := normalizeRelativePath(relativePath)
	return cleanPath == trashRootName || strings.HasPrefix(cleanPath, trashRootName+"/")
}

func buildTrashRelativePath(relativePath string, now time.Time) (string, error) {
	cleanPath := normalizeRelativePath(relativePath)
	if cleanPath == "" {
		return "", errors.New("path is required")
	}
	if isTrashPath(cleanPath) {
		return "", errors.New("item is already in trash")
	}
	stamp := fmt.Sprintf("%s-%09d", now.UTC().Format("20060102-150405"), now.UTC().Nanosecond())
	return filepath.ToSlash(filepath.Join(trashRootName, stamp, filepath.FromSlash(cleanPath))), nil
}

func restorePathFromTrash(trashPath string) (string, error) {
	cleanPath := normalizeRelativePath(trashPath)
	if !isTrashPath(cleanPath) || cleanPath == trashRootName {
		return "", errors.New("invalid trash path")
	}
	parts := strings.Split(cleanPath, "/")
	if len(parts) < 3 {
		return "", errors.New("invalid trash path")
	}
	restoredPath := strings.Join(parts[2:], "/")
	if restoredPath == "" || isTrashPath(restoredPath) {
		return "", errors.New("invalid trash path")
	}
	return restoredPath, nil
}
