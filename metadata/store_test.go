package metadata

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nas/filestore"
)

func TestStoreUserAndDirectorySnapshot(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()
	store, err := Open(filepath.Join(baseDir, "meta.db"), filepath.Join(baseDir, "storage"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	user, err := store.CreateUser(ctx, "alice", "hashed", filepath.Join(baseDir, "storage", "alice"))
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	if err := store.SyncDirectorySnapshot(ctx, user.ID, user.HomeDir, ".", []filestore.Entry{
		{
			Name:         "docs",
			RelativePath: "docs",
			IsDir:        true,
		},
		{
			Name:         "note.txt",
			RelativePath: "note.txt",
			Size:         42,
		},
	}); err != nil {
		t.Fatalf("SyncDirectorySnapshot() error = %v", err)
	}

	nodes, err := store.ListChildren(ctx, user.ID, ".")
	if err != nil {
		t.Fatalf("ListChildren() error = %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("ListChildren() len = %d, want 2", len(nodes))
	}

	if err := store.UpdateUserPassword(ctx, "alice", "new-hash"); err != nil {
		t.Fatalf("UpdateUserPassword() error = %v", err)
	}

	updatedUser, err := store.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername() error = %v", err)
	}
	if updatedUser.Password != "new-hash" {
		t.Fatalf("updated password = %q, want %q", updatedUser.Password, "new-hash")
	}

	queryResult, err := store.QueryChildren(ctx, user.ID, ".", FileQuery{
		Search:   "note",
		SortBy:   "name",
		SortDir:  "asc",
		Page:     1,
		PageSize: 20,
	})
	if err != nil {
		t.Fatalf("QueryChildren() error = %v", err)
	}
	if queryResult.Total != 1 || len(queryResult.Items) != 1 || queryResult.Items[0].Name != "note.txt" {
		t.Fatalf("QueryChildren() result = %#v", queryResult)
	}

	if err := store.ApplyRenamePath(ctx, user.ID, user.HomeDir, "docs", "archives"); err != nil {
		t.Fatalf("ApplyRenamePath() error = %v", err)
	}
	renamedNodes, err := store.QueryChildren(ctx, user.ID, ".", FileQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("QueryChildren() after rename error = %v", err)
	}
	if renamedNodes.Items[0].Name != "archives" {
		t.Fatalf("renamed first node = %q, want %q", renamedNodes.Items[0].Name, "archives")
	}

	if err := store.ApplyDeletePath(ctx, user.ID, "note.txt"); err != nil {
		t.Fatalf("ApplyDeletePath() error = %v", err)
	}
	finalNodes, err := store.QueryChildren(ctx, user.ID, ".", FileQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("final QueryChildren() error = %v", err)
	}
	if finalNodes.Total != 1 {
		t.Fatalf("final total = %d, want 1", finalNodes.Total)
	}
}

func TestImportUserTreeFromAdapterAndUpsertNode(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()
	storageRoot := filepath.Join(baseDir, "storage")
	homeDir := filepath.Join(storageRoot, "bob")
	if err := os.MkdirAll(filepath.Join(homeDir, "docs"), 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, "docs", "guide.txt"), []byte("guide"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store, err := Open(filepath.Join(baseDir, "meta.db"), storageRoot)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	user, err := store.CreateUser(ctx, "bob", "hashed", homeDir)
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	adapter := filestore.NewLocalFSAdapter()
	if err := store.ImportUserTreeFromAdapter(ctx, user.ID, homeDir, adapter); err != nil {
		t.Fatalf("ImportUserTreeFromAdapter() error = %v", err)
	}

	docsNodes, err := store.QueryChildren(ctx, user.ID, "docs", FileQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("QueryChildren(docs) error = %v", err)
	}
	if docsNodes.Total != 1 || docsNodes.Items[0].Name != "guide.txt" {
		t.Fatalf("imported docs listing = %#v", docsNodes)
	}

	if err := store.UpsertNode(ctx, user.ID, homeDir, UpsertNodeInput{
		RelativePath: "docs/new.txt",
		IsDir:        false,
		SizeBytes:    7,
		ModifiedAt:   docsNodes.Items[0].ModifiedAt,
	}); err != nil {
		t.Fatalf("UpsertNode() error = %v", err)
	}

	docsNodes, err = store.QueryChildren(ctx, user.ID, "docs", FileQuery{
		Search:   "new",
		Page:     1,
		PageSize: 20,
	})
	if err != nil {
		t.Fatalf("QueryChildren(new) error = %v", err)
	}
	if docsNodes.Total != 1 || !strings.HasSuffix(docsNodes.Items[0].Path, "new.txt") {
		t.Fatalf("upserted docs listing = %#v", docsNodes)
	}
}

func TestMigrateLegacyUsersAndRepairHomeDirs(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()
	storageRoot := filepath.Join(baseDir, "storage")
	store, err := Open(filepath.Join(baseDir, "meta.db"), storageRoot)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	legacyUsers := []map[string]string{
		{
			"id":       "legacy-alice",
			"username": "alice",
			"password": "hashed-a",
			"home_dir": filepath.Join(storageRoot, "alice"),
		},
		{
			"id":       "legacy-bob",
			"username": "bob",
			"password": "hashed-b",
			"home_dir": "",
		},
	}
	usersFile := filepath.Join(baseDir, "users.json")
	data, err := json.Marshal(legacyUsers)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if err := os.WriteFile(usersFile, data, 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := store.MigrateLegacyUsers(ctx, usersFile); err != nil {
		t.Fatalf("MigrateLegacyUsers() error = %v", err)
	}

	alice, err := store.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername(alice) error = %v", err)
	}
	if alice.HomeDir != filepath.Join(storageRoot, "alice") {
		t.Fatalf("alice home_dir = %q", alice.HomeDir)
	}

	bob, err := store.GetUserByUsername(ctx, "bob")
	if err != nil {
		t.Fatalf("GetUserByUsername(bob) error = %v", err)
	}
	if bob.HomeDir != filepath.Join(storageRoot, "bob") {
		t.Fatalf("bob home_dir = %q", bob.HomeDir)
	}

	if _, err := store.db.ExecContext(ctx, `update users set home_dir = '' where username = 'alice'`); err != nil {
		t.Fatalf("reset alice home_dir error = %v", err)
	}
	if err := store.RepairUserHomeDirs(ctx); err != nil {
		t.Fatalf("RepairUserHomeDirs() error = %v", err)
	}

	alice, err = store.GetUserByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername(alice repaired) error = %v", err)
	}
	if alice.HomeDir != filepath.Join(storageRoot, "alice") {
		t.Fatalf("repaired alice home_dir = %q", alice.HomeDir)
	}
}
