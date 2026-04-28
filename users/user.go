package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"nas/filestore"
	"nas/metadata"
)

// User 用户结构体
type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"password"` // 持久化 bcrypt 哈希，兼容历史明文数据迁移
	HomeDir  string `json:"home_dir"`
}

// 用户存储（测试/初始化回退用，运行时优先使用 SQLite）
var usersMap = make(map[string]*User)

// 存储根目录
var storageRoot = "./storage"

// 用户数据文件（仅用于从旧版 JSON 迁移）
var usersFile = "./users.json"

// SQLite 元数据文件
var dbFile = "./data/nas.db"

var metadataStore *metadata.Store

func configureStorage() {
	if root := os.Getenv("NAS_STORAGE_ROOT"); root != "" {
		storageRoot = filepath.Clean(root)
	}
	if file := os.Getenv("NAS_USERS_FILE"); file != "" {
		usersFile = filepath.Clean(file)
	}
	if file := os.Getenv("NAS_DB_PATH"); file != "" {
		dbFile = filepath.Clean(file)
	}
}

// InitUsers 初始化用户系统
func InitUsers() error {
	configureStorage()

	if err := os.MkdirAll(storageRoot, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(usersFile), 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dbFile), 0755); err != nil {
		return err
	}

	store, err := metadata.Open(dbFile, storageRoot)
	if err != nil {
		return err
	}
	if err := store.MigrateLegacyUsers(context.Background(), usersFile); err != nil {
		_ = store.Close()
		return err
	}
	if err := store.RepairUserHomeDirs(context.Background()); err != nil {
		_ = store.Close()
		return err
	}

	metadataStore = store
	if err := bootstrapMetadataFromStorage(context.Background()); err != nil {
		_ = store.Close()
		metadataStore = nil
		return err
	}
	return nil
}

// MetadataStore 返回全局 SQLite 元数据仓库。
func MetadataStore() *metadata.Store {
	return metadataStore
}

// GetUserByUsername 根据用户名获取用户
func GetUserByUsername(username string) (*User, error) {
	if metadataStore != nil {
		record, err := metadataStore.GetUserByUsername(context.Background(), username)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, errors.New("user not found")
			}
			return nil, err
		}
		return metadataUserToUser(record), nil
	}

	user, exists := usersMap[username]
	if !exists {
		return nil, errors.New("user not found")
	}
	return user, nil
}

// CreateUser 创建新用户
func CreateUser(username, password string) (*User, error) {
	homeDir := filepath.Join(storageRoot, username)
	if err := os.MkdirAll(homeDir, 0755); err != nil {
		return nil, err
	}

	if metadataStore != nil {
		record, err := metadataStore.CreateUser(context.Background(), username, password, homeDir)
		if err != nil {
			if errors.Is(err, metadata.ErrUserAlreadyExists) {
				return nil, errors.New("user already exists")
			}
			return nil, err
		}
		return metadataUserToUser(record), nil
	}

	if _, exists := usersMap[username]; exists {
		return nil, errors.New("user already exists")
	}

	user := &User{
		ID:       username,
		Username: username,
		Password: password,
		HomeDir:  homeDir,
	}
	usersMap[username] = user
	return user, saveLegacyUsers()
}

// UpdateUserPassword 更新用户密码并持久化。
func UpdateUserPassword(username, password string) error {
	if metadataStore != nil {
		if err := metadataStore.UpdateUserPassword(context.Background(), username, password); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errors.New("user not found")
			}
			return err
		}
		return nil
	}

	user, exists := usersMap[username]
	if !exists {
		return errors.New("user not found")
	}

	user.Password = password
	return saveLegacyUsers()
}

// GetUserHomeDir 获取用户主目录
func (u *User) GetHomeDir() string {
	return u.HomeDir
}

func metadataUserToUser(record *metadata.User) *User {
	return &User{
		ID:       record.ID,
		Username: record.Username,
		Password: record.Password,
		HomeDir:  record.HomeDir,
	}
}

func saveLegacyUsers() error {
	var users []*User
	for _, user := range usersMap {
		users = append(users, user)
	}

	data, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(usersFile, data, 0644)
}

func bootstrapMetadataFromStorage(ctx context.Context) error {
	if metadataStore == nil {
		return nil
	}

	adapter := filestore.NewLocalFSAdapter()
	records, err := metadataStore.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, record := range records {
		if err := os.MkdirAll(record.HomeDir, 0755); err != nil {
			return err
		}
		if err := metadataStore.ImportUserTreeFromAdapter(ctx, record.ID, record.HomeDir, adapter); err != nil {
			return err
		}
	}
	return nil
}
