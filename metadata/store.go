package metadata

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nas/filestore"

	_ "modernc.org/sqlite"
)

const defaultBackendID = "local-default"

// Store persists application metadata in SQLite.
type Store struct {
	db          *sql.DB
	storageRoot string
}

// User models a stored NAS user.
type User struct {
	ID        string
	Username  string
	Password  string
	HomeDir   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FileNode models a tracked file or directory in the virtual tree.
type FileNode struct {
	ID           string
	UserID       string
	ParentID     sql.NullString
	Path         string
	Name         string
	NodeType     string
	SizeBytes    int64
	ModifiedAt   time.Time
	MimeType     sql.NullString
	ETag         sql.NullString
	BackendID    string
	ObjectKey    sql.NullString
	PhysicalPath sql.NullString
	Version      int64
	DeletedAt    sql.NullTime
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// FileQuery defines filtering, sorting and pagination for metadata-backed listings.
type FileQuery struct {
	Search   string
	SortBy   string
	SortDir  string
	Page     int
	PageSize int
}

// FileQueryResult is a paginated directory listing.
type FileQueryResult struct {
	Items    []FileNode
	Total    int
	Page     int
	PageSize int
	Search   string
	SortBy   string
	SortDir  string
}

// UpsertNodeInput captures metadata written after file operations.
type UpsertNodeInput struct {
	RelativePath string
	IsDir        bool
	SizeBytes    int64
	ModifiedAt   time.Time
}

type legacyUserRecord struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"password"`
	HomeDir  string `json:"home_dir"`
}

// Open opens or creates the SQLite metadata store.
func Open(dbPath, storageRoot string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	store := &Store{
		db:          db,
		storageRoot: storageRoot,
	}
	if err := store.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Close releases the underlying database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`create table if not exists users (
			id text primary key,
			username text not null unique,
			password_hash text not null,
			home_dir text not null,
			status text not null default 'active',
			quota_bytes integer not null default 0,
			used_bytes integer not null default 0,
			created_at datetime not null,
			updated_at datetime not null
		);`,
		`create table if not exists app_passwords (
			id text primary key,
			user_id text not null,
			name text not null,
			password_hash text not null,
			scope text not null,
			last_used_at datetime,
			expires_at datetime,
			revoked_at datetime,
			created_at datetime not null,
			foreign key (user_id) references users(id)
		);`,
		`create table if not exists storage_backends (
			id text primary key,
			name text not null unique,
			type text not null,
			config_json text not null,
			is_default integer not null default 0,
			enabled integer not null default 1,
			created_at datetime not null
		);`,
		`create table if not exists file_nodes (
			id text primary key,
			user_id text not null,
			parent_id text,
			path text not null,
			name text not null,
			node_type text not null,
			size_bytes integer not null default 0,
			modified_at datetime not null,
			mime_type text,
			etag text,
			backend_id text not null,
			object_key text,
			physical_path text,
			version integer not null default 1,
			deleted_at datetime,
			created_at datetime not null,
			updated_at datetime not null,
			unique(user_id, path),
			unique(user_id, parent_id, name),
			foreign key (user_id) references users(id),
			foreign key (backend_id) references storage_backends(id)
		);`,
		`create table if not exists upload_sessions (
			id text primary key,
			user_id text not null,
			node_id text,
			backend_id text not null,
			upload_id text,
			object_key text,
			status text not null,
			parts_json text,
			expires_at datetime,
			created_at datetime not null
		);`,
		`create table if not exists audit_logs (
			id text primary key,
			user_id text,
			action text not null,
			target_node_id text,
			path text,
			client_ip text,
			user_agent text,
			status text not null,
			detail_json text,
			created_at datetime not null
		);`,
	}

	for _, stmt := range statements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	if err := s.ensureFileNodeColumns(ctx); err != nil {
		return err
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return err
	}

	backendConfig, err := json.Marshal(map[string]string{
		"root": s.storageRoot,
	})
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `
		insert into storage_backends (id, name, type, config_json, is_default, enabled, created_at)
		values (?, ?, 'local', ?, 1, 1, ?)
		on conflict(id) do update set
			name = excluded.name,
			type = excluded.type,
			config_json = excluded.config_json,
			is_default = excluded.is_default,
			enabled = excluded.enabled
	`, defaultBackendID, "Local Storage", string(backendConfig), time.Now().UTC())
	return err
}

func (s *Store) ensureFileNodeColumns(ctx context.Context) error {
	exists, err := s.columnExists(ctx, "file_nodes", "modified_at")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := s.db.ExecContext(ctx, `alter table file_nodes add column modified_at datetime not null default CURRENT_TIMESTAMP`); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureIndexes(ctx context.Context) error {
	indexes := []string{
		`create index if not exists idx_file_nodes_parent_name on file_nodes(user_id, parent_id, node_type, name)`,
		`create index if not exists idx_file_nodes_path on file_nodes(user_id, path)`,
		`create index if not exists idx_file_nodes_search on file_nodes(user_id, parent_id, deleted_at, name)`,
	}
	for _, stmt := range indexes {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) columnExists(ctx context.Context, tableName, columnName string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`pragma table_info(%s)`, tableName))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name string
		var dataType string
		var notNull int
		var defaultValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, columnName) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// UserCount returns the number of stored users.
func (s *Store) UserCount(ctx context.Context) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `select count(*) from users`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// ListUsers returns all known users for startup bootstrap work.
func (s *Store) ListUsers(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id, username, password_hash, home_dir, created_at, updated_at
		from users
		order by username asc
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		user := &User{}
		if err := rows.Scan(&user.ID, &user.Username, &user.Password, &user.HomeDir, &user.CreatedAt, &user.UpdatedAt); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

// MigrateLegacyUsers imports the old JSON-based users file when the database is empty.
func (s *Store) MigrateLegacyUsers(ctx context.Context, usersFile string) error {
	count, err := s.UserCount(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	data, err := os.ReadFile(usersFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var legacyUsers []*legacyUserRecord
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, &legacyUsers); err != nil {
		return err
	}

	for _, user := range legacyUsers {
		homeDir := user.HomeDir
		if strings.TrimSpace(homeDir) == "" {
			homeDir = filepath.Join(s.storageRoot, user.Username)
		}
		if _, err := s.CreateUser(ctx, user.Username, user.Password, homeDir); err != nil && !errors.Is(err, ErrUserAlreadyExists) {
			return err
		}
	}

	return nil
}

// RepairUserHomeDirs backfills empty home_dir values left by older migrations.
func (s *Store) RepairUserHomeDirs(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		select id, username
		from users
		where trim(coalesce(home_dir, '')) = ''
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type repairRecord struct {
		ID       string
		Username string
	}

	var records []repairRecord
	for rows.Next() {
		var record repairRecord
		if err := rows.Scan(&record.ID, &record.Username); err != nil {
			return err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, record := range records {
		homeDir := filepath.Join(s.storageRoot, record.Username)
		if _, err := s.db.ExecContext(ctx, `
			update users
			set home_dir = ?, updated_at = ?
			where id = ?
		`, homeDir, now, record.ID); err != nil {
			return err
		}
	}

	return nil
}

var ErrUserAlreadyExists = errors.New("user already exists")
var ErrNodeNotFound = errors.New("file node not found")

// CreateUser creates a user record and ensures a root directory node exists.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash, homeDir string) (*User, error) {
	now := time.Now().UTC()
	user := &User{
		ID:        newID(),
		Username:  username,
		Password:  passwordHash,
		HomeDir:   homeDir,
		CreatedAt: now,
		UpdatedAt: now,
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		insert into users (id, username, password_hash, home_dir, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?)
	`, user.ID, user.Username, user.Password, user.HomeDir, user.CreatedAt, user.UpdatedAt); err != nil {
		if strings.Contains(err.Error(), "unique") {
			return nil, ErrUserAlreadyExists
		}
		return nil, err
	}

	if err := s.ensureRootNodeTx(ctx, tx, user); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return user, nil
}

// GetUserByUsername fetches a user by username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx, `
		select id, username, password_hash, home_dir, created_at, updated_at
		from users
		where username = ?
	`, username)

	user := &User{}
	if err := row.Scan(&user.ID, &user.Username, &user.Password, &user.HomeDir, &user.CreatedAt, &user.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	return user, nil
}

// UpdateUserPassword updates a stored password hash.
func (s *Store) UpdateUserPassword(ctx context.Context, username, passwordHash string) error {
	result, err := s.db.ExecContext(ctx, `
		update users
		set password_hash = ?, updated_at = ?
		where username = ?
	`, passwordHash, time.Now().UTC(), username)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SyncDirectorySnapshot refreshes metadata for all direct children in a directory.
func (s *Store) SyncDirectorySnapshot(ctx context.Context, userID, homeDir, relativePath string, entries []filestore.Entry) error {
	cleanPath := cleanRelativePath(relativePath)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	parentNode, err := s.ensureDirectoryNodeTx(ctx, tx, userID, homeDir, cleanPath)
	if err != nil {
		return err
	}

	existingRows, err := tx.QueryContext(ctx, `
		select id, path
		from file_nodes
		where user_id = ? and parent_id = ? and deleted_at is null
	`, userID, parentNode.ID)
	if err != nil {
		return err
	}
	defer existingRows.Close()

	existingPaths := make(map[string]string)
	for existingRows.Next() {
		var nodeID string
		var path string
		if err := existingRows.Scan(&nodeID, &path); err != nil {
			return err
		}
		existingPaths[path] = nodeID
	}
	if err := existingRows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		childPath := cleanRelativePath(entry.RelativePath)
		seen[childPath] = struct{}{}
		nodeType := "file"
		if entry.IsDir {
			nodeType = "dir"
		}
		modifiedAt := entry.ModTime.UTC()
		if modifiedAt.IsZero() {
			modifiedAt = now
		}

		if _, err := tx.ExecContext(ctx, `
				insert into file_nodes (
					id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
				) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, null, ?, ?)
				on conflict(user_id, path) do update set
					parent_id = excluded.parent_id,
					name = excluded.name,
					node_type = excluded.node_type,
					size_bytes = excluded.size_bytes,
					modified_at = excluded.modified_at,
					backend_id = excluded.backend_id,
					object_key = excluded.object_key,
					physical_path = excluded.physical_path,
					deleted_at = null,
					updated_at = excluded.updated_at
			`, newID(), userID, parentNode.ID, childPath, entry.Name, nodeType, entry.Size, modifiedAt, defaultBackendID, childPath, filepath.Join(homeDir, filepath.FromSlash(childPath)), now, now); err != nil {
			return err
		}
	}

	for path := range existingPaths {
		if _, ok := seen[path]; ok {
			continue
		}
		if err := s.deletePathTx(ctx, tx, userID, path); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ListChildren returns the database-backed snapshot for a directory.
func (s *Store) ListChildren(ctx context.Context, userID, relativePath string) ([]FileNode, error) {
	result, err := s.QueryChildren(ctx, userID, relativePath, FileQuery{})
	if err != nil {
		return nil, err
	}
	return result.Items, nil
}

// QueryChildren returns a paginated, searchable directory listing from metadata.
func (s *Store) QueryChildren(ctx context.Context, userID, relativePath string, query FileQuery) (*FileQueryResult, error) {
	parentNode, err := s.getNodeByPath(ctx, userID, cleanRelativePath(relativePath))
	if err != nil {
		return nil, err
	}

	query = normalizeFileQuery(query)
	whereParts := []string{
		"user_id = ?",
		"parent_id = ?",
		"deleted_at is null",
	}
	args := []interface{}{userID, parentNode.ID}
	if query.Search != "" {
		whereParts = append(whereParts, "name like ?")
		args = append(args, "%"+query.Search+"%")
	}
	whereClause := strings.Join(whereParts, " and ")

	var total int
	countQuery := `select count(*) from file_nodes where ` + whereClause
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, err
	}
	if total == 0 {
		query.Page = 1
	} else {
		maxPage := (total + query.PageSize - 1) / query.PageSize
		if query.Page > maxPage {
			query.Page = maxPage
		}
	}

	orderColumn := "name"
	switch query.SortBy {
	case "size":
		orderColumn = "size_bytes"
	case "mod_time":
		orderColumn = "modified_at"
	}
	orderDirection := "asc"
	if query.SortDir == "desc" {
		orderDirection = "desc"
	}

	listQuery := fmt.Sprintf(`
		select id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, mime_type, etag, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
		from file_nodes
		where %s
		order by case when node_type = 'dir' then 0 else 1 end, %s %s, name asc
		limit ? offset ?
	`, whereClause, orderColumn, orderDirection)

	listArgs := append(append([]interface{}{}, args...), query.PageSize, (query.Page-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]FileNode, 0, query.PageSize)
	for rows.Next() {
		var node FileNode
		if err := rows.Scan(
			&node.ID,
			&node.UserID,
			&node.ParentID,
			&node.Path,
			&node.Name,
			&node.NodeType,
			&node.SizeBytes,
			&node.ModifiedAt,
			&node.MimeType,
			&node.ETag,
			&node.BackendID,
			&node.ObjectKey,
			&node.PhysicalPath,
			&node.Version,
			&node.DeletedAt,
			&node.CreatedAt,
			&node.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, node)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &FileQueryResult{
		Items:    items,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
		Search:   query.Search,
		SortBy:   query.SortBy,
		SortDir:  query.SortDir,
	}, nil
}

// UpsertNode writes a single file or directory node as the source-of-truth metadata update.
func (s *Store) UpsertNode(ctx context.Context, userID, homeDir string, input UpsertNodeInput) error {
	cleanPath := cleanRelativePath(input.RelativePath)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := s.ensureDirectoryNodeTx(ctx, tx, userID, homeDir, cleanRelativePath(filepath.ToSlash(filepath.Dir(filepath.FromSlash(cleanPath))))); err != nil {
		return err
	}

	nodeType := "file"
	if input.IsDir {
		nodeType = "dir"
	}
	parentPath := cleanRelativePath(filepath.ToSlash(filepath.Dir(filepath.FromSlash(cleanPath))))
	if parentPath == "." {
		parentPath = ""
	}
	parentNode, err := s.getNodeByPathTx(ctx, tx, userID, parentPath)
	if err != nil {
		return err
	}
	modifiedAt := input.ModifiedAt.UTC()
	if modifiedAt.IsZero() {
		modifiedAt = time.Now().UTC()
	}
	now := time.Now().UTC()
	name := filepath.Base(filepath.FromSlash(cleanPath))
	if cleanPath == "" {
		name = ""
	}

	_, err = tx.ExecContext(ctx, `
		insert into file_nodes (
			id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
		) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, null, ?, ?)
		on conflict(user_id, path) do update set
			parent_id = excluded.parent_id,
			name = excluded.name,
			node_type = excluded.node_type,
			size_bytes = excluded.size_bytes,
			modified_at = excluded.modified_at,
			backend_id = excluded.backend_id,
			object_key = excluded.object_key,
			physical_path = excluded.physical_path,
			deleted_at = null,
			updated_at = excluded.updated_at
	`, newID(), userID, parentNode.ID, cleanPath, name, nodeType, input.SizeBytes, modifiedAt, defaultBackendID, cleanPath, filepath.Join(homeDir, filepath.FromSlash(cleanPath)), now, now)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// ImportUserTreeFromAdapter rebuilds metadata from the current filesystem tree.
func (s *Store) ImportUserTreeFromAdapter(ctx context.Context, userID, homeDir string, adapter filestore.Adapter) error {
	if _, err := s.ensureUserRoot(ctx, userID, homeDir); err != nil {
		return err
	}
	return s.importDirectoryRecursive(ctx, userID, homeDir, "", adapter)
}

// ApplyDeletePath removes a node and all descendants from metadata.
func (s *Store) ApplyDeletePath(ctx context.Context, userID, relativePath string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := s.deletePathTx(ctx, tx, userID, relativePath); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ensureUserRoot(ctx context.Context, userID, homeDir string) (*FileNode, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	user := &User{ID: userID, HomeDir: homeDir}
	if err := s.ensureRootNodeTx(ctx, tx, user); err != nil {
		return nil, err
	}
	rootNode, err := s.getNodeByPathTx(ctx, tx, userID, "")
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return rootNode, nil
}

func (s *Store) importDirectoryRecursive(ctx context.Context, userID, homeDir, relativePath string, adapter filestore.Adapter) error {
	entries, err := adapter.ListDir(homeDir, relativePath)
	if err != nil {
		return err
	}
	if err := s.SyncDirectorySnapshot(ctx, userID, homeDir, relativePath, entries); err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir {
			continue
		}
		if err := s.importDirectoryRecursive(ctx, userID, homeDir, entry.RelativePath, adapter); err != nil {
			return err
		}
	}
	return nil
}

// ApplyRenamePath updates a path and its descendants in metadata after a physical rename.
func (s *Store) ApplyRenamePath(ctx context.Context, userID, homeDir, oldRelativePath, newRelativePath string) error {
	oldPath := cleanRelativePath(oldRelativePath)
	newPath := cleanRelativePath(newRelativePath)
	if oldPath == newPath {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	targetNode, err := s.getNodeByPathTx(ctx, tx, userID, oldPath)
	if err != nil {
		return err
	}
	newParentPath := cleanRelativePath(filepath.ToSlash(filepath.Dir(filepath.FromSlash(newPath))))
	if newParentPath == "." {
		newParentPath = ""
	}
	newParentNode, err := s.ensureDirectoryNodeTx(ctx, tx, userID, homeDir, newParentPath)
	if err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `
		select id, path, node_type
		from file_nodes
		where user_id = ? and (path = ? or path like ?)
		order by length(path) asc
	`, userID, oldPath, oldPath+"/%")
	if err != nil {
		return err
	}
	defer rows.Close()

	type renameRow struct {
		ID       string
		Path     string
		NodeType string
	}
	var renameRows []renameRow
	for rows.Next() {
		var row renameRow
		if err := rows.Scan(&row.ID, &row.Path, &row.NodeType); err != nil {
			return err
		}
		renameRows = append(renameRows, row)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, row := range renameRows {
		updatedPath := strings.Replace(row.Path, oldPath, newPath, 1)
		name := filepath.Base(filepath.FromSlash(updatedPath))
		if updatedPath == "" {
			name = ""
		}
		parentPath := cleanRelativePath(filepath.ToSlash(filepath.Dir(filepath.FromSlash(updatedPath))))
		if parentPath == "." {
			parentPath = ""
		}
		parentID := sql.NullString{}
		if updatedPath != "" {
			parentNode, err := s.getNodeByPathTx(ctx, tx, userID, parentPath)
			if err != nil {
				return err
			}
			parentID = sql.NullString{String: parentNode.ID, Valid: true}
		}
		if row.ID == targetNode.ID {
			parentID = sql.NullString{String: newParentNode.ID, Valid: true}
		}

		if _, err := tx.ExecContext(ctx, `
			update file_nodes
			set parent_id = ?, path = ?, name = ?, object_key = ?, physical_path = ?, updated_at = ?
			where id = ?
		`, nullableStringValue(parentID), updatedPath, name, updatedPath, filepath.Join(homeDir, filepath.FromSlash(updatedPath)), now, row.ID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) ensureRootNodeTx(ctx context.Context, tx *sql.Tx, user *User) error {
	now := time.Now().UTC()
	_, err := tx.ExecContext(ctx, `
		insert into file_nodes (
			id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
		) values (?, ?, null, '', '', 'dir', 0, ?, ?, '', ?, 1, null, ?, ?)
		on conflict(user_id, path) do update set
			node_type = excluded.node_type,
			modified_at = excluded.modified_at,
			backend_id = excluded.backend_id,
			object_key = excluded.object_key,
			physical_path = excluded.physical_path,
			deleted_at = null,
			updated_at = excluded.updated_at
	`, newID(), user.ID, now, defaultBackendID, user.HomeDir, now, now)
	return err
}

func (s *Store) ensureDirectoryNodeTx(ctx context.Context, tx *sql.Tx, userID, homeDir, relativePath string) (*FileNode, error) {
	cleanPath := cleanRelativePath(relativePath)
	if cleanPath == "" {
		row := tx.QueryRowContext(ctx, `
				select id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, mime_type, etag, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
				from file_nodes
				where user_id = ? and path = ''
			`, userID)
		var node FileNode
		if err := row.Scan(
			&node.ID, &node.UserID, &node.ParentID, &node.Path, &node.Name, &node.NodeType, &node.SizeBytes, &node.ModifiedAt,
			&node.MimeType, &node.ETag, &node.BackendID, &node.ObjectKey, &node.PhysicalPath, &node.Version,
			&node.DeletedAt, &node.CreatedAt, &node.UpdatedAt,
		); err != nil {
			return nil, err
		}
		return &node, nil
	}

	parts := strings.Split(cleanPath, "/")
	currentPath := ""
	var parent *FileNode
	for _, part := range parts {
		if currentPath == "" {
			currentPath = part
		} else {
			currentPath += "/" + part
		}

		node, err := s.getNodeByPathTx(ctx, tx, userID, currentPath)
		if err == nil {
			parent = node
			continue
		}
		if !errors.Is(err, ErrNodeNotFound) {
			return nil, err
		}

		parentPath := filepath.ToSlash(filepath.Dir(filepath.FromSlash(currentPath)))
		if parentPath == "." {
			parentPath = ""
		}
		parentNode, err := s.getNodeByPathTx(ctx, tx, userID, parentPath)
		if err != nil {
			return nil, err
		}

		now := time.Now().UTC()
		_, err = tx.ExecContext(ctx, `
				insert into file_nodes (
					id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
				) values (?, ?, ?, ?, ?, 'dir', 0, ?, ?, ?, ?, 1, null, ?, ?)
			`, newID(), userID, parentNode.ID, currentPath, part, now, defaultBackendID, currentPath, filepath.Join(homeDir, filepath.FromSlash(currentPath)), now, now)
		if err != nil {
			return nil, err
		}

		node, err = s.getNodeByPathTx(ctx, tx, userID, currentPath)
		if err != nil {
			return nil, err
		}
		parent = node
	}

	if parent == nil {
		return nil, ErrNodeNotFound
	}
	return parent, nil
}

func (s *Store) getNodeByPath(ctx context.Context, userID, relativePath string) (*FileNode, error) {
	return s.getNodeByPathTx(ctx, nil, userID, relativePath)
}

func (s *Store) getNodeByPathTx(ctx context.Context, tx *sql.Tx, userID, relativePath string) (*FileNode, error) {
	query := `
		select id, user_id, parent_id, path, name, node_type, size_bytes, modified_at, mime_type, etag, backend_id, object_key, physical_path, version, deleted_at, created_at, updated_at
		from file_nodes
		where user_id = ? and path = ? and deleted_at is null
	`

	var row *sql.Row
	if tx != nil {
		row = tx.QueryRowContext(ctx, query, userID, cleanRelativePath(relativePath))
	} else {
		row = s.db.QueryRowContext(ctx, query, userID, cleanRelativePath(relativePath))
	}
	var node FileNode
	if err := row.Scan(
		&node.ID,
		&node.UserID,
		&node.ParentID,
		&node.Path,
		&node.Name,
		&node.NodeType,
		&node.SizeBytes,
		&node.ModifiedAt,
		&node.MimeType,
		&node.ETag,
		&node.BackendID,
		&node.ObjectKey,
		&node.PhysicalPath,
		&node.Version,
		&node.DeletedAt,
		&node.CreatedAt,
		&node.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNodeNotFound
		}
		return nil, err
	}
	return &node, nil
}

func (s *Store) deletePathTx(ctx context.Context, tx *sql.Tx, userID, relativePath string) error {
	cleanPath := cleanRelativePath(relativePath)
	likePattern := cleanPath + "/%"
	_, err := tx.ExecContext(ctx, `
		delete from file_nodes
		where user_id = ? and (path = ? or path like ?)
	`, userID, cleanPath, likePattern)
	return err
}

func normalizeFileQuery(query FileQuery) FileQuery {
	query.Search = strings.TrimSpace(query.Search)
	switch query.SortBy {
	case "size", "mod_time":
	default:
		query.SortBy = "name"
	}
	switch query.SortDir {
	case "desc":
	default:
		query.SortDir = "asc"
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 100
	}
	if query.PageSize > 200 {
		query.PageSize = 200
	}
	return query
}

func nullableStringValue(value sql.NullString) interface{} {
	if !value.Valid {
		return nil
	}
	return value.String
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

func newID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return fmt.Sprintf("%x", raw[:])
	}
	return fmt.Sprintf("%d", time.Now().UTC().UnixNano())
}
