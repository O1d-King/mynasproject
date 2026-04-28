package filestore

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Entry describes a directory entry in the virtual file tree.
type Entry struct {
	Name         string
	RelativePath string
	Size         int64
	ModTime      time.Time
	IsDir        bool
}

// ObjectInfo describes a file or directory stored by an adapter.
type ObjectInfo struct {
	Name         string
	RelativePath string
	PhysicalPath string
	Size         int64
	ModTime      time.Time
	IsDir        bool
}

// Adapter abstracts the underlying storage backend.
type Adapter interface {
	ListDir(baseDir, relativePath string) ([]Entry, error)
	Stat(baseDir, relativePath string) (ObjectInfo, error)
	OpenRead(baseDir, relativePath string) (io.ReadCloser, ObjectInfo, error)
	WriteFile(baseDir, dirRelativePath, fileName string, src io.Reader) (ObjectInfo, error)
	Mkdir(baseDir, relativePath string) (ObjectInfo, error)
	Delete(baseDir, relativePath string) error
	Rename(baseDir, oldRelativePath, newRelativePath string) (ObjectInfo, error)
	ResolvePath(baseDir, relativePath string) (string, error)
}

// LocalFSAdapter stores content directly on the local filesystem.
type LocalFSAdapter struct{}

// NewLocalFSAdapter creates a local filesystem-backed adapter.
func NewLocalFSAdapter() *LocalFSAdapter {
	return &LocalFSAdapter{}
}

func (a *LocalFSAdapter) ListDir(baseDir, relativePath string) ([]Entry, error) {
	fullPath, err := a.ResolvePath(baseDir, relativePath)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, err
	}

	result := make([]Entry, 0, len(entries))
	cleanRelativePath := cleanRelativePath(relativePath)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		childRelativePath := cleanChildRelativePath(cleanRelativePath, entry.Name())
		result = append(result, Entry{
			Name:         entry.Name(),
			RelativePath: childRelativePath,
			Size:         info.Size(),
			ModTime:      info.ModTime(),
			IsDir:        entry.IsDir(),
		})
	}

	return result, nil
}

func (a *LocalFSAdapter) Stat(baseDir, relativePath string) (ObjectInfo, error) {
	fullPath, err := a.ResolvePath(baseDir, relativePath)
	if err != nil {
		return ObjectInfo{}, err
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		return ObjectInfo{}, err
	}

	return objectInfoFromStat(fullPath, cleanRelativePath(relativePath), info), nil
}

func (a *LocalFSAdapter) OpenRead(baseDir, relativePath string) (io.ReadCloser, ObjectInfo, error) {
	fullPath, err := a.ResolvePath(baseDir, relativePath)
	if err != nil {
		return nil, ObjectInfo{}, err
	}

	file, err := os.Open(fullPath)
	if err != nil {
		return nil, ObjectInfo{}, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, ObjectInfo{}, err
	}

	objectInfo := objectInfoFromStat(fullPath, cleanRelativePath(relativePath), info)
	if objectInfo.IsDir {
		_ = file.Close()
		return nil, ObjectInfo{}, errors.New("cannot open directory for read")
	}

	return file, objectInfo, nil
}

func (a *LocalFSAdapter) WriteFile(baseDir, dirRelativePath, fileName string, src io.Reader) (ObjectInfo, error) {
	cleanDirPath := cleanRelativePath(dirRelativePath)
	targetDir, err := a.ResolvePath(baseDir, cleanDirPath)
	if err != nil {
		return ObjectInfo{}, err
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return ObjectInfo{}, err
	}

	targetRelativePath := cleanChildRelativePath(cleanDirPath, fileName)
	targetFullPath, err := a.ResolvePath(baseDir, targetRelativePath)
	if err != nil {
		return ObjectInfo{}, err
	}

	dst, err := os.Create(targetFullPath)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return ObjectInfo{}, err
	}

	return a.Stat(baseDir, targetRelativePath)
}

func (a *LocalFSAdapter) Mkdir(baseDir, relativePath string) (ObjectInfo, error) {
	fullPath, err := a.ResolvePath(baseDir, relativePath)
	if err != nil {
		return ObjectInfo{}, err
	}

	if err := os.MkdirAll(fullPath, 0755); err != nil {
		return ObjectInfo{}, err
	}

	return a.Stat(baseDir, relativePath)
}

func (a *LocalFSAdapter) Delete(baseDir, relativePath string) error {
	fullPath, err := a.ResolvePath(baseDir, relativePath)
	if err != nil {
		return err
	}
	return os.RemoveAll(fullPath)
}

func (a *LocalFSAdapter) Rename(baseDir, oldRelativePath, newRelativePath string) (ObjectInfo, error) {
	oldFullPath, err := a.ResolvePath(baseDir, oldRelativePath)
	if err != nil {
		return ObjectInfo{}, err
	}
	newFullPath, err := a.ResolvePath(baseDir, newRelativePath)
	if err != nil {
		return ObjectInfo{}, err
	}
	if err := os.MkdirAll(filepath.Dir(newFullPath), 0755); err != nil {
		return ObjectInfo{}, err
	}
	if err := os.Rename(oldFullPath, newFullPath); err != nil {
		return ObjectInfo{}, err
	}
	return a.Stat(baseDir, newRelativePath)
}

func (a *LocalFSAdapter) ResolvePath(baseDir, relativePath string) (string, error) {
	cleanBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}

	cleanRelativePath := cleanRelativePath(relativePath)
	fullPath := filepath.Join(cleanBaseDir, filepath.FromSlash(cleanRelativePath))
	rel, err := filepath.Rel(cleanBaseDir, fullPath)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("path escapes storage root")
	}

	return fullPath, nil
}

func cleanRelativePath(relativePath string) string {
	cleanPath := filepath.ToSlash(filepath.Clean(relativePath))
	switch cleanPath {
	case ".", "/":
		return ""
	default:
		return strings.TrimPrefix(cleanPath, "./")
	}
}

func cleanChildRelativePath(parentRelativePath, childName string) string {
	if parentRelativePath == "" {
		return childName
	}
	return parentRelativePath + "/" + childName
}

func objectInfoFromStat(fullPath, relativePath string, info os.FileInfo) ObjectInfo {
	return ObjectInfo{
		Name:         info.Name(),
		RelativePath: relativePath,
		PhysicalPath: fullPath,
		Size:         info.Size(),
		ModTime:      info.ModTime(),
		IsDir:        info.IsDir(),
	}
}
