package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port         string
	DBPath       string
	SessionTTL   time.Duration
	BaseURL      string
	BaseHost     string
	AgentVersion string
	DownloadDir  string
	StoreDir     string
	SeedDir      string
	// BasePath 是应用被反代/网关挂在子路径时的前缀（如 /nav）。
	// 留空表示挂在根路径，行为与以前完全一致。
	BasePath string
	// SocketPath 是额外监听的 Unix Socket 路径。统一网关按 socket 找上游，
	// 光有 TCP 端口的话网关入口会 502。留空表示只监听 TCP。
	SocketPath string
}

func Load() Config {
	days := 7
	if v, err := strconv.Atoi(os.Getenv("SESSION_TTL")); err == nil && v > 0 {
		days = v
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./data/scout.db"
	}
	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:" + port
	}
	baseHost := strings.TrimPrefix(strings.TrimPrefix(baseURL, "https://"), "http://")
	if i := strings.IndexAny(baseHost, "/:"); i > 0 {
		baseHost = baseHost[:i]
	}
	if baseHost == "" {
		baseHost = "localhost"
	}
	version := os.Getenv("AGENT_VERSION")
	if version == "" {
		version = "0.4.3"
	}
	downloadDir := os.Getenv("DOWNLOAD_DIR")
	if downloadDir == "" {
		downloadDir = "./data/downloads"
	}
	storeDir := os.Getenv("STORE_DIR")
	if storeDir == "" {
		storeDir = "./data/favicons"
	}
	// 镜像内置客户端产物的目录，留空表示不启用（普通部署无需关心）。
	seedDir := os.Getenv("SEED_DIR")
	basePath := strings.TrimRight(strings.TrimSpace(os.Getenv("BASE_PATH")), "/")
	if basePath != "" && !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	return Config{
		Port:         port,
		DBPath:       dbPath,
		SessionTTL:   time.Duration(days) * 24 * time.Hour,
		BaseURL:      strings.TrimRight(baseURL, "/"),
		BaseHost:     baseHost,
		AgentVersion: version,
		DownloadDir:  downloadDir,
		StoreDir:     storeDir,
		SeedDir:      seedDir,
		BasePath:     basePath,
		SocketPath:   strings.TrimSpace(os.Getenv("SOCKET_PATH")),
	}
}
