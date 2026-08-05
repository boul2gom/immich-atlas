package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/goccy/go-json"
	"github.com/guimartins/immich-atlas/internal/models"
)

var (
	envURL          string
	envPublicURL    string
	envKey          string
	envRefreshHours float64
	dataDir         string
	uploadDir       string
	port            string

	fileConfig models.Config
	mu         sync.RWMutex
)

func init() {
	dataDir = os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "/appdata"
		if err := os.MkdirAll(dataDir, 0755); err != nil {
			dataDir = "./data"
		}
	}
	uploadDir = os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "/upload"
	}
	port = os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if u := os.Getenv("IMMICH_URL"); u != "" {
		envURL = strings.TrimRight(u, "/")
	}
	if pu := os.Getenv("IMMICH_PUBLIC_URL"); pu != "" {
		envPublicURL = strings.TrimRight(pu, "/")
	}
	envKey = os.Getenv("IMMICH_API_KEY")
	if rh := os.Getenv("REFRESH_HOURS"); rh != "" {
		if val, err := strconv.ParseFloat(rh, 64); err == nil {
			envRefreshHours = val
		}
	}

	_ = Load()
}

func GetConfigFilePath() string {
	return filepath.Join(dataDir, "config.json")
}
func GetDataDir() string {
	return dataDir
}
func GetUploadDir() string {
	return uploadDir
}
func GetPort() string {
	return port
}

func Load() error {
	mu.Lock()
	defer mu.Unlock()
	
	b, err := os.ReadFile(GetConfigFilePath())
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &fileConfig)
}

func Save(c models.Config) error {
	mu.Lock()
	defer mu.Unlock()

	fileConfig = c
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(fileConfig, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(GetConfigFilePath(), b, 0600)
}

func Get() models.Config {
	mu.RLock()
	defer mu.RUnlock()

	c := models.Config{
		ImmichURL:    envURL,
		PublicURL:    envPublicURL,
		APIKey:       envKey,
		RefreshHours: envRefreshHours,
	}
	if c.ImmichURL == "" {
		c.ImmichURL = fileConfig.ImmichURL
	}
	if c.PublicURL == "" {
		c.PublicURL = fileConfig.PublicURL
	}
	if c.APIKey == "" {
		c.APIKey = fileConfig.APIKey
	}
	if c.RefreshHours == 0 {
		if fileConfig.RefreshHours > 0 {
			c.RefreshHours = fileConfig.RefreshHours
		} else {
			c.RefreshHours = 24
		}
	}
	return c
}

func IsConfigured() bool {
	c := Get()
	return c.ImmichURL != "" && c.APIKey != ""
}

func GetStatus() models.ConfigStatus {
	c := Get()
	var st models.ConfigStatus
	st.ImmichURL = c.ImmichURL
	st.PublicURL = c.PublicURL
	st.APIKeySet = c.APIKey != ""
	st.RefreshHours = c.RefreshHours
	
	_, err := os.Stat(uploadDir)
	st.UploadDirMounted = err == nil

	st.EnvLocked.URL = envURL != ""
	st.EnvLocked.PublicURL = envPublicURL != ""
	st.EnvLocked.Key = envKey != ""
	st.EnvLocked.RefreshHours = envRefreshHours > 0

	return st
}
