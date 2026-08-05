package models

import "time"

// AtlasVersion is the version of Immich Atlas
const AtlasVersion = "0.2.0" // Ported to Go

// Config represents the application configuration
type Config struct {
	ImmichURL    string  `json:"immichUrl"`
	PublicURL    string  `json:"publicUrl,omitempty"`
	APIKey       string  `json:"apiKey"`
	RefreshHours float64 `json:"refreshHours"`
}

// ConfigStatus is returned by the /api/config GET endpoint
type ConfigStatus struct {
	ImmichURL        string `json:"immichUrl"`
	PublicURL        string `json:"publicUrl,omitempty"`
	APIKeySet        bool   `json:"apiKeySet"`
	RefreshHours     float64 `json:"refreshHours"`
	UploadDirMounted bool   `json:"uploadDirMounted"`
	EnvLocked        struct {
		URL          bool `json:"url"`
		PublicURL    bool `json:"publicUrl"`
		Key          bool `json:"key"`
		RefreshHours bool `json:"refreshHours"`
	} `json:"envLocked"`
}

// Status represents the background collector status
type Status struct {
	Running     bool   `json:"running"`
	Phase       string `json:"phase"`
	Detail      string `json:"detail"`
	StartedAt   string `json:"startedAt"`
	LastError   string `json:"lastError"`
	Configured  bool   `json:"configured"`
	GeneratedAt string `json:"generatedAt"`
	Version     string `json:"version"`
}

// Report wraps the final report data
type Report struct {
	GeneratedAt string        `json:"generatedAt"`
	Data        ReportData    `json:"data"`
	Previous    *PreviousData `json:"previous"`
	History     []HistoryEntry `json:"history"`
}

// PreviousData is the minimal data saved from the previous run to compute deltas
type PreviousData struct {
	GeneratedAt string `json:"generatedAt"`
	Totals      Totals `json:"totals"`
}

// HistoryEntry is a snapshot in time of the library size
type HistoryEntry struct {
	At         string `json:"at"`
	TotalBytes int64  `json:"totalBytes"`
	TotalCount int64  `json:"totalCount"`
	PhotoBytes int64  `json:"photoBytes"`
	VideoBytes int64  `json:"videoBytes"`
}

type ReportData struct {
	Server      ServerInfo    `json:"server"`
	Totals      Totals        `json:"totals"`
	UsageByUser []UserUsage   `json:"usageByUser"`
	Storage     *StorageInfo  `json:"storage"`
	ByMonth     []StatEntry   `json:"byMonth"`
	ByYear      []StatEntry   `json:"byYear"`
	ByExt       []StatEntry   `json:"byExt"`
	ByCamera    []StatEntry   `json:"byCamera"`
	Albums      []AlbumEntry  `json:"albums"`
	People      []PersonEntry `json:"people"`
	TopVideos   []VideoEntry  `json:"topVideos"`
	DiskFolders []FolderEntry `json:"diskFolders"`
}

type ServerInfo struct {
	URL          string `json:"url"`
	PublicURL    string `json:"publicUrl,omitempty"`
	Version      string `json:"version"`
	AtlasVersion string `json:"atlasVersion"`
}

type Totals struct {
	PhotoCount   int64 `json:"photoCount"`
	VideoCount   int64 `json:"videoCount"`
	PhotoBytes   int64 `json:"photoBytes"`
	VideoBytes   int64 `json:"videoBytes"`
	FavCount     int64 `json:"favCount"`
	VideoSeconds int64 `json:"videoSeconds"`
	NoDateCount  int64 `json:"noDateCount"`
	AlbumCount   int64 `json:"albumCount"`
	PeopleTotal  int64 `json:"peopleTotal"`
}

type UserUsage struct {
	Name   string `json:"name"`
	Photos int64  `json:"photos"`
	Videos int64  `json:"videos"`
	Usage  int64  `json:"usage"`
	Quota  int64  `json:"quota"`
}

type StorageInfo struct {
	DiskUse       string `json:"diskUse"`
	DiskSize      string `json:"diskSize"`
	DiskAvailable string `json:"diskAvailable"`
}

type StatEntry struct {
	Key    string `json:"key"`
	Count  int64  `json:"count"`
	Bytes  int64  `json:"bytes"`
	Photos int64  `json:"photos"`
	Videos int64  `json:"videos"`
}

type AlbumEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Count  int64  `json:"count"`
	Photos int64  `json:"photos"`
	Videos int64  `json:"videos"`
	Bytes  int64  `json:"bytes"`
	Shared bool   `json:"shared"`
}

type PersonEntry struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Bytes int64  `json:"bytes"` // -1 if not sized
}

type VideoEntry struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Size        int64      `json:"size"`
	DurationSec float64    `json:"durationSec"`
	Date        *time.Time `json:"date"`
}

type FolderEntry struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
	Bytes int64  `json:"bytes"`
	Files int64  `json:"files"`
}
