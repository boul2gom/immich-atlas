package storage

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/goccy/go-json"
	"github.com/guimartins/immich-atlas/internal/config"
	"github.com/guimartins/immich-atlas/internal/models"
)

var (
	cacheFile   string
	historyFile string

	cachedReport atomic.Pointer[models.Report]
	history      []models.HistoryEntry
	historyCap   = 180
)

func Init() {
	cacheFile = filepath.Join(config.GetDataDir(), "report.json")
	historyFile = filepath.Join(config.GetDataDir(), "history.json")

	// Load history
	if b, err := os.ReadFile(historyFile); err == nil {
		json.Unmarshal(b, &history)
	}

	// Load report
	if b, err := os.ReadFile(cacheFile); err == nil {
		var rep models.Report
		if err := json.Unmarshal(b, &rep); err == nil {
			cachedReport.Store(&rep)
		}
	}
}

func GetReport() *models.Report {
	return cachedReport.Load()
}

func SaveReport(data *models.ReportData) error {
	var previous *models.PreviousData
	oldRep := cachedReport.Load()
	if oldRep != nil {
		previous = &models.PreviousData{
			GeneratedAt: oldRep.GeneratedAt,
			Totals:      oldRep.Data.Totals,
		}
	}

	genAt := time.Now().Format(time.RFC3339)
	t := data.Totals

	history = append(history, models.HistoryEntry{
		At:         genAt,
		TotalBytes: t.PhotoBytes + t.VideoBytes,
		TotalCount: t.PhotoCount + t.VideoCount,
		PhotoBytes: t.PhotoBytes,
		VideoBytes: t.VideoBytes,
	})

	if len(history) > historyCap {
		history = history[len(history)-historyCap:]
	}

	rep := &models.Report{
		GeneratedAt: genAt,
		Data:        *data,
		Previous:    previous,
		History:     history,
	}

	// Save to disk
	os.MkdirAll(config.GetDataDir(), 0755)
	
	if b, err := json.Marshal(history); err == nil {
		os.WriteFile(historyFile, b, 0644)
	}
	
	if b, err := json.Marshal(rep); err == nil {
		os.WriteFile(cacheFile, b, 0644)
	}

	// Swap atomic pointer lock-free
	cachedReport.Store(rep)
	return nil
}

func AgeHours() float64 {
	r := cachedReport.Load()
	if r == nil {
		return 999999
	}
	t, err := time.Parse(time.RFC3339, r.GeneratedAt)
	if err != nil {
		return 999999
	}
	return time.Since(t).Hours()
}
