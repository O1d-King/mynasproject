package users

import (
	"path/filepath"
	"testing"
)

func TestSanitizePathBlocksTraversal(t *testing.T) {
	baseDir := filepath.Join("storage", "alice")

	if _, err := SanitizePath(baseDir, ".."); err == nil {
		t.Fatal("SanitizePath() allowed parent directory traversal")
	}

	safePath, err := SanitizePath(baseDir, "docs/readme.txt")
	if err != nil {
		t.Fatalf("SanitizePath() error = %v", err)
	}

	expected := filepath.Join(baseDir, "docs", "readme.txt")
	if safePath != expected {
		t.Fatalf("SanitizePath() = %q, want %q", safePath, expected)
	}
}

func TestValidateLeafName(t *testing.T) {
	validName, err := ValidateLeafName("notes.txt")
	if err != nil {
		t.Fatalf("ValidateLeafName() error = %v", err)
	}
	if validName != "notes.txt" {
		t.Fatalf("ValidateLeafName() = %q, want %q", validName, "notes.txt")
	}

	invalidNames := []string{"", ".", "..", "a/b.txt", `a\b.txt`}
	for _, name := range invalidNames {
		if _, err := ValidateLeafName(name); err == nil {
			t.Fatalf("ValidateLeafName(%q) should fail", name)
		}
	}
}
