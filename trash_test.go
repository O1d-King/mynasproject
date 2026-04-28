package main

import (
	"testing"
	"time"
)

func TestBuildTrashRelativePath(t *testing.T) {
	now := time.Date(2026, 3, 31, 15, 30, 0, 123, time.UTC)
	trashPath, err := buildTrashRelativePath("docs/readme.txt", now)
	if err != nil {
		t.Fatalf("buildTrashRelativePath() error = %v", err)
	}
	if got, wantPrefix := trashPath, ".trash/20260331-153000-000000123/docs/readme.txt"; got != wantPrefix {
		t.Fatalf("trash path = %q, want %q", got, wantPrefix)
	}
}

func TestRestorePathFromTrash(t *testing.T) {
	restored, err := restorePathFromTrash(".trash/20260331-153000-000000123/docs/readme.txt")
	if err != nil {
		t.Fatalf("restorePathFromTrash() error = %v", err)
	}
	if restored != "docs/readme.txt" {
		t.Fatalf("restored path = %q, want %q", restored, "docs/readme.txt")
	}
}

func TestRestorePathFromTrashRejectsInvalidPath(t *testing.T) {
	if _, err := restorePathFromTrash("docs/readme.txt"); err == nil {
		t.Fatal("restorePathFromTrash() should reject non-trash path")
	}
}
