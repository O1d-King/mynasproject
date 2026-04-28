package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"nas/filestore"
	"nas/metadata"
	"nas/users"
)

var storageAdapter filestore.Adapter = filestore.NewLocalFSAdapter()

const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 30 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 60 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
)

func getServerDurationFromEnv(key string, fallback time.Duration) time.Duration {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func createHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: getServerDurationFromEnv("NAS_READ_HEADER_TIMEOUT", defaultReadHeaderTimeout),
		ReadTimeout:       getServerDurationFromEnv("NAS_READ_TIMEOUT", defaultReadTimeout),
		WriteTimeout:      getServerDurationFromEnv("NAS_WRITE_TIMEOUT", defaultWriteTimeout),
		IdleTimeout:       getServerDurationFromEnv("NAS_IDLE_TIMEOUT", defaultIdleTimeout),
	}
}

func serveHTTPServer(server *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), getServerDurationFromEnv("NAS_SHUTDOWN_TIMEOUT", defaultShutdownTimeout))
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func repairMetadata(ctx context.Context, user *users.User, relativePaths ...string) error {
	store := users.MetadataStore()
	if store == nil || user == nil {
		return nil
	}

	seen := make(map[string]struct{}, len(relativePaths))
	for _, relativePath := range relativePaths {
		cleanPath := normalizeRelativePath(relativePath)
		if _, ok := seen[cleanPath]; ok {
			continue
		}
		seen[cleanPath] = struct{}{}

		entries, err := storageAdapter.ListDir(user.HomeDir, cleanPath)
		if err != nil {
			if os.IsNotExist(err) {
				if cleanPath == "" {
					continue
				}
				if err := store.ApplyDeletePath(ctx, user.ID, cleanPath); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if err := store.SyncDirectorySnapshot(ctx, user.ID, user.HomeDir, cleanPath, entries); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	logFile, err := os.OpenFile("server.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
	}
	defer logFile.Close()

	log.SetOutput(logFile)
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)
	log.Println("===== Server starting =====")

	if err := users.ValidateSecurityConfig(); err != nil {
		log.Fatalf("Invalid security configuration: %v", err)
	}

	if err := users.InitUsers(); err != nil {
		log.Fatalf("Failed to initialize users system: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/register", users.RegisterHandler)
	mux.HandleFunc("/api/auth/login", users.LoginHandler)
	mux.HandleFunc("/api/auth/logout", users.LogoutHandler)
	mux.HandleFunc("/api/auth/me", users.AuthMiddleware(users.CurrentUserHandler))
	mux.HandleFunc("/api/auth/change-password", users.AuthMiddleware(users.ChangePasswordHandler))
	mux.HandleFunc("/api/files", users.AuthMiddleware(handleFiles))
	mux.HandleFunc("/api/upload", users.AuthMiddleware(handleUpload))
	mux.HandleFunc("/api/download", users.AuthMiddleware(handleDownload))
	mux.HandleFunc("/api/mkdir", users.AuthMiddleware(handleMkdir))
	mux.HandleFunc("/api/delete", users.AuthMiddleware(handleDelete))
	mux.HandleFunc("/api/restore", users.AuthMiddleware(handleRestore))
	mux.HandleFunc("/api/rename", users.AuthMiddleware(handleRename))
	mux.HandleFunc("/api/preview", users.AuthMiddleware(handlePreview))
	mux.Handle("/", http.FileServer(http.Dir("./frontend/dist")))

	port := os.Getenv("NAS_PORT")
	if port == "" {
		port = "8888"
	}
	addr := ":" + port
	server := createHTTPServer(addr, mux)
	logStartupConfig(port)
	log.Printf("Server starting on port %s...", port)
	if err := serveHTTPServer(server); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func logStartupConfig(port string) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	storageRoot := resolveConfigPath(cwd, "NAS_STORAGE_ROOT", "./storage")
	usersFile := resolveConfigPath(cwd, "NAS_USERS_FILE", "./users.json")
	dbFile := resolveConfigPath(cwd, "NAS_DB_PATH", "./data/nas.db")
	frontendDist := resolveConfigPath(cwd, "", "./frontend/dist")

	if info, err := os.Stat(frontendDist); err != nil {
		log.Printf("Startup config: frontend_dist=%s (unavailable: %v)", frontendDist, err)
	} else {
		log.Printf("Startup config: frontend_dist=%s (exists=%t, dir=%t)", frontendDist, true, info.IsDir())
	}
	log.Printf("Startup config: cwd=%s", cwd)
	log.Printf("Startup config: port=%s, storage_adapter=%T", port, storageAdapter)
	log.Printf("Startup config: storage_root=%s", storageRoot)
	log.Printf("Startup config: users_file=%s", usersFile)
	log.Printf("Startup config: db_file=%s", dbFile)
}

func resolveConfigPath(cwd, envKey, fallback string) string {
	value := fallback
	if envKey != "" {
		if configured := strings.TrimSpace(os.Getenv(envKey)); configured != "" {
			value = configured
		}
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(cwd, value))
}

type FileInfo struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
	IsDir   bool      `json:"is_dir"`
}

type FileListResponse struct {
	Items    []FileInfo `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
	Search   string     `json:"search"`
	SortBy   string     `json:"sort_by"`
	SortDir  string     `json:"sort_dir"`
}

func normalizeRelativePath(path string) string {
	cleanPath := filepath.ToSlash(filepath.Clean(path))
	switch cleanPath {
	case ".", "/":
		return ""
	default:
		return strings.TrimPrefix(cleanPath, "./")
	}
}

func parsePositiveInt(rawValue string, fallbackValue int) int {
	if rawValue == "" {
		return fallbackValue
	}
	parsedValue, err := strconv.Atoi(rawValue)
	if err != nil || parsedValue <= 0 {
		return fallbackValue
	}
	return parsedValue
}

func handleFiles(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodGet, false) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}

	path := r.URL.Query().Get("path")
	if path == "" {
		path = "."
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sortBy := strings.TrimSpace(r.URL.Query().Get("sort_by"))
	sortDir := strings.TrimSpace(r.URL.Query().Get("sort_dir"))
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	pageSize := parsePositiveInt(r.URL.Query().Get("page_size"), 100)
	relativePath := normalizeRelativePath(path)

	if _, err := users.SanitizePath(user.HomeDir, path); err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}

	store := users.MetadataStore()
	if store == nil {
		users.SendJSONResponse(w, http.StatusOK, FileListResponse{
			Items:    []FileInfo{},
			Total:    0,
			Page:     1,
			PageSize: pageSize,
			Search:   search,
			SortBy:   "name",
			SortDir:  "asc",
		})
		return
	}

	queryResult, err := store.QueryChildren(r.Context(), user.ID, relativePath, metadata.FileQuery{
		Search:   search,
		SortBy:   sortBy,
		SortDir:  sortDir,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		if errors.Is(err, metadata.ErrNodeNotFound) {
			users.SendErrorResponse(w, http.StatusNotFound, "Directory not found")
			return
		}
		log.Printf("handleFiles query failed for user=%s path=%s: %v", user.Username, relativePath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to list files")
		return
	}

	response := FileListResponse{
		Items:    make([]FileInfo, 0, len(queryResult.Items)),
		Total:    queryResult.Total,
		Page:     queryResult.Page,
		PageSize: queryResult.PageSize,
		Search:   queryResult.Search,
		SortBy:   queryResult.SortBy,
		SortDir:  queryResult.SortDir,
	}
	for _, node := range queryResult.Items {
		response.Items = append(response.Items, FileInfo{
			Name:    node.Name,
			Path:    node.Path,
			Size:    node.SizeBytes,
			ModTime: node.ModifiedAt,
			IsDir:   node.NodeType == "dir",
		})
	}
	users.SendJSONResponse(w, http.StatusOK, response)
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodPost, true) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}
	if !parseMultipartFormWithLimit(w, r) {
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		users.SendErrorResponse(w, http.StatusBadRequest, "File is required")
		return
	}
	defer file.Close()

	safeFileName, err := users.ValidateLeafName(filepath.Base(header.Filename))
	if err != nil {
		users.SendErrorResponse(w, http.StatusBadRequest, "Invalid filename")
		return
	}

	path := r.FormValue("path")
	if path == "" {
		path = "."
	}
	if _, err := users.SanitizePath(user.HomeDir, path); err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}

	relativeDirPath := normalizeRelativePath(path)
	objectInfo, err := storageAdapter.WriteFile(user.HomeDir, relativeDirPath, safeFileName, file)
	if err != nil {
		log.Printf("handleUpload write failed for user=%s path=%s file=%s: %v", user.Username, relativeDirPath, safeFileName, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to save file")
		return
	}

	if store := users.MetadataStore(); store != nil {
		uploadedRelativePath := normalizeRelativePath(objectInfo.RelativePath)
		if err := store.UpsertNode(r.Context(), user.ID, user.HomeDir, metadata.UpsertNodeInput{
			RelativePath: uploadedRelativePath,
			IsDir:        false,
			SizeBytes:    objectInfo.Size,
			ModifiedAt:   objectInfo.ModTime,
		}); err != nil {
			log.Printf("handleUpload metadata update failed for user=%s path=%s: %v", user.Username, uploadedRelativePath, err)
			if repairErr := repairMetadata(r.Context(), user, relativeDirPath); repairErr != nil {
				log.Printf("handleUpload metadata repair failed for user=%s dir=%s: %v", user.Username, relativeDirPath, repairErr)
				users.SendErrorResponse(w, http.StatusInternalServerError, "File saved but metadata synchronization failed")
				return
			}
		}
	}

	relativePath, err := users.GetRelativePath(user.HomeDir, objectInfo.PhysicalPath)
	if err != nil {
		log.Printf("handleUpload relative path build failed for user=%s file=%s: %v", user.Username, safeFileName, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to save file")
		return
	}

	users.SendSuccessResponse(w, map[string]interface{}{
		"path": normalizeRelativePath(relativePath),
	})
}

func handleDownload(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodGet, false) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}

	filePath := r.URL.Query().Get("file")
	if filePath == "" {
		users.SendErrorResponse(w, http.StatusBadRequest, "File path is required")
		return
	}
	if _, err := users.SanitizePath(user.HomeDir, filePath); err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}

	relativeFilePath := normalizeRelativePath(filePath)
	fileInfo, err := storageAdapter.Stat(user.HomeDir, relativeFilePath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusNotFound, "File not found")
		return
	}
	if fileInfo.IsDir {
		users.SendErrorResponse(w, http.StatusBadRequest, "Cannot download a directory")
		return
	}

	file, _, err := storageAdapter.OpenRead(user.HomeDir, relativeFilePath)
	if err != nil {
		log.Printf("handleDownload open failed for user=%s path=%s: %v", user.Username, relativeFilePath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to open file")
		return
	}
	defer file.Close()

	setAttachmentHeaders(w, filepath.Base(filePath), "application/octet-stream", fileInfo.Size)
	if _, err := io.Copy(w, file); err != nil {
		log.Printf("handleDownload stream failed for user=%s path=%s: %v", user.Username, relativeFilePath, err)
	}
}

func handleMkdir(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodPost, true) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}
	if !parseMultipartFormWithLimit(w, r) {
		return
	}

	dirName, err := users.ValidateLeafName(r.FormValue("name"))
	if err != nil {
		users.SendErrorResponse(w, http.StatusBadRequest, "Invalid directory name")
		return
	}
	path := r.FormValue("path")
	if path == "" {
		path = "."
	}

	targetRelativePath := normalizeRelativePath(filepath.Join(path, dirName))
	targetFullPath, err := users.SanitizePath(user.HomeDir, filepath.Join(path, dirName))
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}
	if _, err := os.Stat(targetFullPath); err == nil {
		users.SendErrorResponse(w, http.StatusConflict, "Directory already exists")
		return
	}

	if _, err := storageAdapter.Mkdir(user.HomeDir, targetRelativePath); err != nil {
		log.Printf("handleMkdir failed for user=%s path=%s: %v", user.Username, targetRelativePath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to create directory")
		return
	}
	if store := users.MetadataStore(); store != nil {
		if err := store.UpsertNode(r.Context(), user.ID, user.HomeDir, metadata.UpsertNodeInput{
			RelativePath: targetRelativePath,
			IsDir:        true,
			SizeBytes:    0,
			ModifiedAt:   time.Now().UTC(),
		}); err != nil {
			log.Printf("handleMkdir metadata update failed for user=%s path=%s: %v", user.Username, targetRelativePath, err)
			parentRelativePath := normalizeRelativePath(path)
			if repairErr := repairMetadata(r.Context(), user, parentRelativePath); repairErr != nil {
				log.Printf("handleMkdir metadata repair failed for user=%s dir=%s: %v", user.Username, parentRelativePath, repairErr)
				users.SendErrorResponse(w, http.StatusInternalServerError, "Directory created but metadata synchronization failed")
				return
			}
		}
	}
	users.SendSuccessResponse(w, map[string]interface{}{})
}

func handleDelete(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodPost, true) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}
	if !parseMultipartFormWithLimit(w, r) {
		return
	}

	filePath := r.FormValue("file")
	if filePath == "" {
		users.SendErrorResponse(w, http.StatusBadRequest, "File path is required")
		return
	}
	sanitizedPath, err := users.SanitizePath(user.HomeDir, filePath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}
	if _, err := os.Stat(sanitizedPath); err != nil {
		users.SendErrorResponse(w, http.StatusNotFound, "File not found")
		return
	}

	relativeFilePath := normalizeRelativePath(filePath)
	if isTrashPath(relativeFilePath) {
		if err := storageAdapter.Delete(user.HomeDir, relativeFilePath); err != nil {
			log.Printf("handleDelete permanent delete failed for user=%s path=%s: %v", user.Username, relativeFilePath, err)
			users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to permanently delete item")
			return
		}
		if store := users.MetadataStore(); store != nil {
			if err := store.ApplyDeletePath(r.Context(), user.ID, relativeFilePath); err != nil {
				log.Printf("handleDelete metadata permanent delete failed for user=%s path=%s: %v", user.Username, relativeFilePath, err)
				parentRelativePath := normalizeRelativePath(filepath.Dir(relativeFilePath))
				if repairErr := repairMetadata(r.Context(), user, parentRelativePath); repairErr != nil {
					log.Printf("handleDelete metadata repair failed for user=%s dir=%s: %v", user.Username, parentRelativePath, repairErr)
					users.SendErrorResponse(w, http.StatusInternalServerError, "Item deleted but metadata synchronization failed")
					return
				}
			}
		}
		users.SendSuccessResponse(w, map[string]interface{}{"trashed": false, "deleted": true})
		return
	}

	trashRelativePath, err := buildTrashRelativePath(relativeFilePath, time.Now())
	if err != nil {
		users.SendErrorResponse(w, http.StatusBadRequest, "Invalid delete target")
		return
	}
	if _, err := storageAdapter.Rename(user.HomeDir, relativeFilePath, trashRelativePath); err != nil {
		log.Printf("handleDelete move-to-trash failed for user=%s path=%s trash=%s: %v", user.Username, relativeFilePath, trashRelativePath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to delete item")
		return
	}
	if store := users.MetadataStore(); store != nil {
		if err := store.ApplyRenamePath(r.Context(), user.ID, user.HomeDir, relativeFilePath, trashRelativePath); err != nil {
			log.Printf("handleDelete metadata trash-move failed for user=%s path=%s trash=%s: %v", user.Username, relativeFilePath, trashRelativePath, err)
			sourceDir := normalizeRelativePath(filepath.Dir(relativeFilePath))
			trashDir := normalizeRelativePath(filepath.Dir(trashRelativePath))
			if repairErr := repairMetadata(r.Context(), user, sourceDir, trashDir); repairErr != nil {
				log.Printf("handleDelete metadata repair failed for user=%s srcDir=%s dstDir=%s: %v", user.Username, sourceDir, trashDir, repairErr)
				users.SendErrorResponse(w, http.StatusInternalServerError, "Item moved but metadata synchronization failed")
				return
			}
		}
	}
	users.SendSuccessResponse(w, map[string]interface{}{"trashed": true})
}

func handleRestore(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodPost, true) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}
	if !parseMultipartFormWithLimit(w, r) {
		return
	}

	filePath := r.FormValue("file")
	if filePath == "" {
		users.SendErrorResponse(w, http.StatusBadRequest, "File path is required")
		return
	}

	relativeTrashPath := normalizeRelativePath(filePath)
	restorePath, err := restorePathFromTrash(relativeTrashPath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusBadRequest, "Invalid trash path")
		return
	}

	sanitizedTrashPath, err := users.SanitizePath(user.HomeDir, relativeTrashPath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}
	if _, err := os.Stat(sanitizedTrashPath); err != nil {
		users.SendErrorResponse(w, http.StatusNotFound, "File not found")
		return
	}

	sanitizedRestorePath, err := users.SanitizePath(user.HomeDir, restorePath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}
	if _, err := os.Stat(sanitizedRestorePath); err == nil {
		users.SendErrorResponse(w, http.StatusConflict, "Restore target already exists")
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to validate restore target")
		return
	}

	if _, err := storageAdapter.Rename(user.HomeDir, relativeTrashPath, restorePath); err != nil {
		log.Printf("handleRestore failed for user=%s trash=%s restore=%s: %v", user.Username, relativeTrashPath, restorePath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to restore item")
		return
	}
	if store := users.MetadataStore(); store != nil {
		if err := store.ApplyRenamePath(r.Context(), user.ID, user.HomeDir, relativeTrashPath, restorePath); err != nil {
			log.Printf("handleRestore metadata rename failed for user=%s trash=%s restore=%s: %v", user.Username, relativeTrashPath, restorePath, err)
			trashDir := normalizeRelativePath(filepath.Dir(relativeTrashPath))
			restoreDir := normalizeRelativePath(filepath.Dir(restorePath))
			if repairErr := repairMetadata(r.Context(), user, trashDir, restoreDir); repairErr != nil {
				log.Printf("handleRestore metadata repair failed for user=%s trashDir=%s restoreDir=%s: %v", user.Username, trashDir, restoreDir, repairErr)
				users.SendErrorResponse(w, http.StatusInternalServerError, "Item restored but metadata synchronization failed")
				return
			}
		}
	}
	users.SendSuccessResponse(w, map[string]interface{}{"restored": true, "path": restorePath})
}

func handleRename(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodPost, true) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}
	if !parseMultipartFormWithLimit(w, r) {
		return
	}

	oldPath := r.FormValue("old_path")
	newName, err := users.ValidateLeafName(r.FormValue("new_name"))
	if oldPath == "" || err != nil {
		users.SendErrorResponse(w, http.StatusBadRequest, "Old path and valid new name are required")
		return
	}

	sanitizedOldPath, err := users.SanitizePath(user.HomeDir, oldPath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}
	oldDir := filepath.Dir(sanitizedOldPath)
	oldDirRelative, err := users.GetRelativePath(user.HomeDir, oldDir)
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Invalid target directory")
		return
	}
	sanitizedNewPath, err := users.SanitizePath(user.HomeDir, filepath.Join(oldDirRelative, newName))
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Invalid new name")
		return
	}
	if _, err := os.Stat(sanitizedOldPath); err != nil {
		users.SendErrorResponse(w, http.StatusNotFound, "File not found")
		return
	}
	if _, err := os.Stat(sanitizedNewPath); err == nil {
		users.SendErrorResponse(w, http.StatusConflict, "Target name already exists")
		return
	}

	relativeOldPath := normalizeRelativePath(oldPath)
	relativeNewPath, err := users.GetRelativePath(user.HomeDir, sanitizedNewPath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Invalid new name")
		return
	}
	if _, err := storageAdapter.Rename(user.HomeDir, relativeOldPath, relativeNewPath); err != nil {
		log.Printf("handleRename failed for user=%s old=%s new=%s: %v", user.Username, relativeOldPath, relativeNewPath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to rename item")
		return
	}
	if store := users.MetadataStore(); store != nil {
		if err := store.ApplyRenamePath(r.Context(), user.ID, user.HomeDir, relativeOldPath, relativeNewPath); err != nil {
			log.Printf("handleRename metadata update failed for user=%s old=%s new=%s: %v", user.Username, relativeOldPath, relativeNewPath, err)
			oldDir := normalizeRelativePath(filepath.Dir(relativeOldPath))
			newDir := normalizeRelativePath(filepath.Dir(relativeNewPath))
			if repairErr := repairMetadata(r.Context(), user, oldDir, newDir); repairErr != nil {
				log.Printf("handleRename metadata repair failed for user=%s oldDir=%s newDir=%s: %v", user.Username, oldDir, newDir, repairErr)
				users.SendErrorResponse(w, http.StatusInternalServerError, "Item renamed but metadata synchronization failed")
				return
			}
		}
	}
	users.SendSuccessResponse(w, map[string]interface{}{})
}

func handlePreview(w http.ResponseWriter, r *http.Request) {
	if !prepareHandler(w, r, http.MethodGet, false) {
		return
	}
	user, ok := currentUserFromContext(w, r)
	if !ok {
		return
	}

	filePath := r.URL.Query().Get("file")
	if filePath == "" {
		users.SendErrorResponse(w, http.StatusBadRequest, "File path is required")
		return
	}
	if _, err := users.SanitizePath(user.HomeDir, filePath); err != nil {
		users.SendErrorResponse(w, http.StatusForbidden, "Access denied")
		return
	}

	relativeFilePath := normalizeRelativePath(filePath)
	fileInfo, err := storageAdapter.Stat(user.HomeDir, relativeFilePath)
	if err != nil {
		users.SendErrorResponse(w, http.StatusNotFound, "File not found")
		return
	}
	if fileInfo.IsDir {
		users.SendErrorResponse(w, http.StatusBadRequest, "Cannot preview a directory")
		return
	}

	contentType, ok := previewContentType(filePath)
	if !ok {
		users.SendErrorResponse(w, http.StatusBadRequest, "File type not supported for preview")
		return
	}
	file, _, err := storageAdapter.OpenRead(user.HomeDir, relativeFilePath)
	if err != nil {
		log.Printf("handlePreview open failed for user=%s path=%s: %v", user.Username, relativeFilePath, err)
		users.SendErrorResponse(w, http.StatusInternalServerError, "Failed to open file")
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", contentType)
	if _, err := io.Copy(w, file); err != nil {
		log.Printf("handlePreview stream failed for user=%s path=%s: %v", user.Username, relativeFilePath, err)
	}
}
