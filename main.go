package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-json"
	"github.com/guimartins/immich-atlas/internal/collector"
	"github.com/guimartins/immich-atlas/internal/config"
	"github.com/guimartins/immich-atlas/internal/immich"
	"github.com/guimartins/immich-atlas/internal/models"
	"github.com/guimartins/immich-atlas/internal/storage"
	"github.com/lmittmann/tint"
	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/html"
	"github.com/tdewolff/minify/v2/js"
)

//go:embed web/index.html
var webFS embed.FS

var (
	refreshMu    sync.Mutex
	minifiedHTML []byte
	gzippedHTML  []byte
)

func initLogger() {
	slog.SetDefault(slog.New(tint.NewHandler(os.Stdout, &tint.Options{
		Level:      slog.LevelDebug,
		TimeFormat: time.TimeOnly,
	})))
}

func prepareFrontend() {
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		slog.Error("Failed to read embedded index.html", "error", err)
		return
	}

	m := minify.New()
	m.AddFunc("text/html", html.Minify)
	m.AddFunc("text/css", css.Minify)
	m.AddFunc("application/javascript", js.Minify)

	minified, err := m.Bytes("text/html", raw)
	if err != nil {
		slog.Error("Failed to minify frontend", "error", err)
		minifiedHTML = raw
	} else {
		minifiedHTML = minified
	}

	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	if _, err := gz.Write(minifiedHTML); err == nil {
		gz.Close()
		gzippedHTML = b.Bytes()
	} else {
		slog.Error("Failed to gzip frontend", "error", err)
	}
}

func triggerRefresh(ctx context.Context) bool {
	if !refreshMu.TryLock() {
		return false
	}
	
	collector.GlobalStatus.Running = true
	collector.GlobalStatus.StartedAt = time.Now().Format(time.RFC3339)
	collector.GlobalStatus.LastError = ""
	
	go func() {
		defer refreshMu.Unlock()
		defer func() {
			collector.GlobalStatus.Running = false
			collector.SetStatusPhase("", "")
		}()
		
		slog.Info("Starting library background collection")
		
		c := config.Get()
		client := immich.NewClient(c.ImmichURL, c.APIKey)
		
		data, err := collector.Collect(context.Background(), client)
		if err != nil {
			slog.Error("Collection failed", "error", err)
			collector.GlobalStatus.LastError = err.Error()
			return
		}
		
		if err := storage.SaveReport(data); err != nil {
			slog.Error("Failed to save report cache", "error", err)
			collector.GlobalStatus.LastError = err.Error()
			return
		}
		
		slog.Info("Report successfully generated and cached")
	}()
	return true
}

type gzipResponseWriter struct {
	http.ResponseWriter
	Writer *gzip.Writer
}

func (w gzipResponseWriter) Write(b []byte) (int, error) {
	return w.Writer.Write(b)
}

func jsonResponse(w http.ResponseWriter, r *http.Request, code int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(code)
		gz := gzip.NewWriter(w)
		defer gz.Close()
		if err := json.NewEncoder(gz).Encode(data); err != nil {
			slog.Error("Failed to write JSON response", "error", err)
		}
	} else {
		w.WriteHeader(code)
		if err := json.NewEncoder(w).Encode(data); err != nil {
			slog.Error("Failed to write JSON response", "error", err)
		}
	}
}

func main() {
	initLogger()
	slog.Info("Starting Immich Atlas (Go Backend)", "version", models.AtlasVersion)
	
	prepareFrontend()
	
	storage.Init()
	rep := storage.GetReport()
	if rep != nil {
		slog.Info("Cache loaded", "generatedAt", rep.GeneratedAt)
	}
	
	mux := http.NewServeMux()
	
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400, must-revalidate")
		
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && len(gzippedHTML) > 0 {
			w.Header().Set("Content-Encoding", "gzip")
			w.Write(gzippedHTML)
		} else {
			w.Write(minifiedHTML)
		}
	})
	
	mux.HandleFunc("GET /api/report", func(w http.ResponseWriter, r *http.Request) {
		rep := storage.GetReport()
		if rep == nil {
			jsonResponse(w, r, http.StatusNotFound, map[string]string{"error": "no report yet"})
			return
		}
		jsonResponse(w, r, http.StatusOK, rep)
	})
	
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		st := collector.GlobalStatus
		st.Configured = config.IsConfigured()
		st.Version = models.AtlasVersion
		
		rep := storage.GetReport()
		if rep != nil {
			st.GeneratedAt = rep.GeneratedAt
		}
		jsonResponse(w, r, http.StatusOK, st)
	})
	
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, r, http.StatusOK, config.GetStatus())
	})
	
	mux.HandleFunc("POST /api/config", func(w http.ResponseWriter, r *http.Request) {
		var body models.Config
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			jsonResponse(w, r, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
		
		st := config.GetStatus()
		c := config.Get()
		
		newURL := strings.TrimRight(body.ImmichURL, "/")
		if st.EnvLocked.URL {
			newURL = c.ImmichURL
		}
		
		newPublicURL := strings.TrimRight(body.PublicURL, "/")
		if st.EnvLocked.PublicURL {
			newPublicURL = c.PublicURL
		}
		
		newKey := body.APIKey
		if st.EnvLocked.Key {
			newKey = c.APIKey
		} else if newKey == "" {
			newKey = c.APIKey
		}
		
		if newURL == "" || newKey == "" {
			jsonResponse(w, r, http.StatusBadRequest, map[string]string{"error": "immichUrl and apiKey are required"})
			return
		}
		
		// Validate against Immich server
		client := immich.NewClient(newURL, newKey)
		var about immich.ServerAbout
		if err := client.Do(r.Context(), "GET", "/server/about", nil, &about); err != nil {
			slog.Error("Failed to reach Immich server during config", "error", err)
			msg := fmt.Sprintf("Could not validate API key against %s: %v", newURL, err)
			jsonResponse(w, r, http.StatusBadRequest, map[string]string{"error": msg})
			return
		}
		
		rh := body.RefreshHours
		if rh <= 0 {
			rh = 24
		}
		
		err := config.Save(models.Config{
			ImmichURL:    newURL,
			PublicURL:    newPublicURL,
			APIKey:       newKey,
			RefreshHours: rh,
		})
		if err != nil {
			slog.Error("Failed to save config", "error", err, "dataDir", config.GetDataDir())
			jsonResponse(w, r, http.StatusInternalServerError, map[string]string{"error": "failed to save config"})
			return
		}
		
		jsonResponse(w, r, http.StatusOK, map[string]interface{}{"ok": true, "immichVersion": about.Version})
		
		if storage.GetReport() == nil {
			triggerRefresh(context.Background())
		}
	})
	
	mux.HandleFunc("POST /api/refresh", func(w http.ResponseWriter, r *http.Request) {
		if !config.IsConfigured() {
			jsonResponse(w, r, http.StatusBadRequest, map[string]string{"error": "not configured"})
			return
		}
		started := triggerRefresh(context.Background())
		jsonResponse(w, r, http.StatusAccepted, map[string]interface{}{"started": started})
	})
	
	// Background scheduler
	go func() {
		// Initial check
		if config.IsConfigured() && storage.AgeHours() > config.Get().RefreshHours {
			triggerRefresh(context.Background())
		}
		ticker := time.NewTicker(15 * time.Minute)
		for range ticker.C {
			if config.IsConfigured() && !collector.GlobalStatus.Running {
				if storage.AgeHours() > config.Get().RefreshHours {
					triggerRefresh(context.Background())
				}
			}
		}
	}()
	
	port := config.GetPort()
	slog.Info("Server listening", "port", port, "configured", config.IsConfigured())
	if err := http.ListenAndServe("0.0.0.0:"+port, mux); err != nil {
		slog.Error("Server stopped", "error", err)
		os.Exit(1)
	}
}
