package filestore

import (
	"os"
	"strings"
	"testing"
)

func TestLocalFSAdapterLifecycle(t *testing.T) {
	baseDir := t.TempDir()
	adapter := NewLocalFSAdapter()

	if _, err := adapter.Mkdir(baseDir, "docs"); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	info, err := adapter.WriteFile(baseDir, "docs", "readme.txt", strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if info.RelativePath != "docs/readme.txt" {
		t.Fatalf("WriteFile() relative path = %q", info.RelativePath)
	}

	entries, err := adapter.ListDir(baseDir, "docs")
	if err != nil {
		t.Fatalf("ListDir() error = %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "readme.txt" {
		t.Fatalf("ListDir() entries = %#v", entries)
	}

	reader, objectInfo, err := adapter.OpenRead(baseDir, "docs/readme.txt")
	if err != nil {
		t.Fatalf("OpenRead() error = %v", err)
	}
	_ = reader.Close()
	if objectInfo.Size != 5 {
		t.Fatalf("OpenRead() size = %d, want 5", objectInfo.Size)
	}

	renamedInfo, err := adapter.Rename(baseDir, "docs/readme.txt", "docs/guide.txt")
	if err != nil {
		t.Fatalf("Rename() error = %v", err)
	}
	if renamedInfo.RelativePath != "docs/guide.txt" {
		t.Fatalf("Rename() relative path = %q", renamedInfo.RelativePath)
	}

	if err := adapter.Delete(baseDir, "docs/guide.txt"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(baseDir + string(os.PathSeparator) + "docs" + string(os.PathSeparator) + "guide.txt"); !os.IsNotExist(err) {
		t.Fatalf("Delete() expected file to be removed, stat err = %v", err)
	}
}

func TestLocalFSAdapterBlocksPathEscape(t *testing.T) {
	adapter := NewLocalFSAdapter()
	if _, err := adapter.ResolvePath(t.TempDir(), "../outside"); err == nil {
		t.Fatal("ResolvePath() should reject path traversal")
	}
}
