package collector

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guimartins/immich-atlas/internal/config"
	"github.com/guimartins/immich-atlas/internal/immich"
	"github.com/guimartins/immich-atlas/internal/models"
	"golang.org/x/sync/errgroup"
)

var (
	GlobalStatus models.Status
	mu           sync.Mutex
)

func SetStatusPhase(phase, detail string) {
	mu.Lock()
	defer mu.Unlock()
	GlobalStatus.Phase = phase
	GlobalStatus.Detail = detail
}

func UpdateStatusDetail(detail string) {
	mu.Lock()
	defer mu.Unlock()
	GlobalStatus.Detail = detail
}

func durationSec(a immich.Asset) float64 {
	switch v := a.Duration.(type) {
	case float64:
		return v / 1000 // ms to s
	case string:
		if strings.Contains(v, ":") {
			parts := strings.Split(v, ":")
			if len(parts) >= 3 {
				h, _ := strconv.ParseFloat(parts[0], 64)
				m, _ := strconv.ParseFloat(parts[1], 64)
				s, _ := strconv.ParseFloat(parts[2], 64)
				return h*3600 + m*60 + s
			}
		}
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			return n / 1000
		}
	}
	return 0
}

func parseAssetDate(a immich.Asset) *time.Time {
	var c string
	if a.ExifInfo != nil && a.ExifInfo.DateTimeOriginal != "" {
		c = a.ExifInfo.DateTimeOriginal
	} else if a.LocalDateTime != "" {
		c = a.LocalDateTime
	} else if a.FileCreatedAt != "" {
		c = a.FileCreatedAt
	}
	if c == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, c)
	if err == nil {
		return &t
	}
	t, err = time.Parse(time.RFC3339, c)
	if err == nil {
		return &t
	}
	return nil
}

func Collect(ctx context.Context, client *immich.Client) (*models.ReportData, error) {
	SetStatusPhase("Querying server", "")
	
	var about immich.ServerAbout
	if err := client.Do(ctx, "GET", "/server/about", nil, &about); err != nil {
		return nil, err
	}
	
	var stats immich.ServerStatistics
	if err := client.Do(ctx, "GET", "/server/statistics", nil, &stats); err != nil {
		return nil, err
	}
	
	var storage immich.ServerStorage
	client.Do(ctx, "GET", "/server/storage", nil, &storage) // ignore error, optional
	
	SetStatusPhase("Fetching assets", "0")
	
	// Aggregators
	byExt := make(map[string]*models.StatEntry)
	byCamera := make(map[string]*models.StatEntry)
	byMonth := make(map[string]*models.StatEntry)
	byYear := make(map[string]*models.StatEntry)
	
	var totals models.Totals
	var seen int64
	
	var videoHeapSize VideoHeapSize
	var videoHeapDuration VideoHeapDuration
	
	var aggMu sync.Mutex
	
	bump := func(m map[string]*models.StatEntry, key string, size int64, isVideo bool) {
		v, ok := m[key]
		if !ok {
			v = &models.StatEntry{Key: key}
			m[key] = v
		}
		v.Count++
		v.Bytes += size
		if isVideo {
			v.Videos++
		} else {
			v.Photos++
		}
	}

	processAsset := func(a immich.Asset) {
		aggMu.Lock()
		defer aggMu.Unlock()
		
		seen++
		var size int64
		if a.ExifInfo != nil {
			size = int64(a.ExifInfo.FileSizeInByte)
		}
		
		isVideo := a.Type == "VIDEO"
		if isVideo {
			totals.VideoCount++
			totals.VideoBytes += size
		} else {
			totals.PhotoCount++
			totals.PhotoBytes += size
		}
		if a.IsFavorite {
			totals.FavCount++
		}
		
		ext := strings.ToLower(filepath.Ext(a.OriginalFileName))
		if ext == "" {
			ext = "(no ext)"
		}
		bump(byExt, ext, size, isVideo)
		
		if a.ExifInfo != nil && a.ExifInfo.Model != "" {
			make := a.ExifInfo.Make
			model := a.ExifInfo.Model
			cam := model
			if make != "" && !strings.HasPrefix(strings.ToLower(model), strings.ToLower(make)) {
				cam = make + " " + model
			}
			bump(byCamera, cam, size, isVideo)
		}
		
		dt := parseAssetDate(a)
		if dt != nil {
			mk := dt.Format("2006-01") // YYYY-MM
			bump(byMonth, mk, size, isVideo)
			bump(byYear, dt.Format("2006"), size, isVideo)
		} else {
			totals.NoDateCount++
		}
		
		if isVideo {
			dur := durationSec(a)
			totals.VideoSeconds += int64(dur)
			ve := models.VideoEntry{
				ID:          a.ID,
				Name:        a.OriginalFileName,
				Size:        size,
				DurationSec: dur,
				Date:        dt,
			}
			PushSize(&videoHeapSize, ve, 200)
			PushDuration(&videoHeapDuration, ve, 200)
		}
	}
	
	// Fetch pagination strategy
	cursor := 1
	batchSize := 5
	for cursor > 0 {
		g, gCtx := errgroup.WithContext(ctx)
		g.SetLimit(batchSize)
		
		var nextCursor int
		var nextMu sync.Mutex
		var hasItems bool
		
		for i := 0; i < batchSize; i++ {
			page := cursor + i
			g.Go(func() error {
				req := immich.SearchMetadataRequest{Page: page, Size: 1000, WithExif: true}
				var res immich.SearchMetadataResponse
				err := client.Do(gCtx, "POST", "/search/metadata", req, &res)
				if err != nil {
					return nil // graceful degradation on some page errors
				}
				
				for _, a := range res.Assets.Items {
					processAsset(a)
				}
				
				nextMu.Lock()
				if len(res.Assets.Items) > 0 {
					hasItems = true
					if res.Assets.NextPage != "" && res.Assets.NextPage != "0" {
						nc, _ := strconv.Atoi(res.Assets.NextPage)
						if nc > nextCursor {
							nextCursor = nc
						}
					}
				}
				nextMu.Unlock()
				return nil
			})
		}
		g.Wait()
		
		UpdateStatusDetail(strconv.FormatInt(seen, 10))
		if !hasItems || nextCursor == 0 {
			break
		}
		cursor = nextCursor
	}

	// Merge video heaps
	seenVideoIds := make(map[string]bool)
	var topVideos []models.VideoEntry
	for _, v := range videoHeapSize {
		if !seenVideoIds[v.ID] {
			seenVideoIds[v.ID] = true
			topVideos = append(topVideos, v)
		}
	}
	for _, v := range videoHeapDuration {
		if !seenVideoIds[v.ID] {
			seenVideoIds[v.ID] = true
			topVideos = append(topVideos, v)
		}
	}

	// Fetch albums
	SetStatusPhase("Scanning albums", "")
	var rawAlbums []immich.Album
	client.Do(ctx, "GET", "/albums", nil, &rawAlbums)
	
	var albums []models.AlbumEntry
	var albumsDone int
	gAlbums, gCtx := errgroup.WithContext(ctx)
	gAlbums.SetLimit(8)
	var albMu sync.Mutex
	
	for _, raw := range rawAlbums {
		a := raw
		gAlbums.Go(func() error {
			var bytes int64
			var photos, videosN int64
			
			// Paginate assets in album
			p := 1
			for {
				req := immich.SearchMetadataRequest{Page: p, Size: 1000, WithExif: true, AlbumIDs: []string{a.ID}}
				var res immich.SearchMetadataResponse
				if err := client.Do(gCtx, "POST", "/search/metadata", req, &res); err != nil {
					break
				}
				for _, item := range res.Assets.Items {
					if item.ExifInfo != nil {
						bytes += int64(item.ExifInfo.FileSizeInByte)
					}
					if item.Type == "VIDEO" {
						videosN++
					} else {
						photos++
					}
				}
				if res.Assets.NextPage == "" || res.Assets.NextPage == "0" {
					break
				}
				p, _ = strconv.Atoi(res.Assets.NextPage)
			}
			
			albMu.Lock()
			albumsDone++
			UpdateStatusDetail(fmt.Sprintf("%d/%d: %s", albumsDone, len(rawAlbums), a.AlbumName))
			albums = append(albums, models.AlbumEntry{
				ID:     a.ID,
				Name:   a.AlbumName,
				Count:  a.AssetCount,
				Photos: photos,
				Videos: videosN,
				Bytes:  bytes,
				Shared: a.Shared,
			})
			albMu.Unlock()
			return nil
		})
	}
	gAlbums.Wait()
	sort.Slice(albums, func(i, j int) bool { return albums[i].Bytes > albums[j].Bytes })
	totals.AlbumCount = int64(len(albums))

	// Fetch people
	SetStatusPhase("Scanning people", "")
	var rawPeople []immich.Person
	pg := 1
	for {
		var pr immich.PeopleResponse
		if err := client.Do(ctx, "GET", fmt.Sprintf("/people?size=1000&page=%d&withHidden=false", pg), nil, &pr); err != nil {
			break
		}
		rawPeople = append(rawPeople, pr.People...)
		totals.PeopleTotal = pr.Total
		if !pr.HasNextPage {
			break
		}
		pg++
	}

	var peopleDone int
	var peopleRows []models.PersonEntry
	gPeople, gCtx := errgroup.WithContext(ctx)
	gPeople.SetLimit(20)
	for _, p := range rawPeople {
		person := p
		gPeople.Go(func() error {
			var pStats immich.PersonStatistics
			client.Do(gCtx, "GET", fmt.Sprintf("/people/%s/statistics", person.ID), nil, &pStats)
			
			albMu.Lock()
			peopleDone++
			if peopleDone%25 == 0 || peopleDone == len(rawPeople) {
				UpdateStatusDetail(fmt.Sprintf("%d/%d", peopleDone, len(rawPeople)))
			}
			name := person.Name
			if name == "" {
				name = "(unnamed)"
			}
			peopleRows = append(peopleRows, models.PersonEntry{
				ID:    person.ID,
				Name:  name,
				Count: pStats.Assets,
				Bytes: -1,
			})
			albMu.Unlock()
			return nil
		})
	}
	gPeople.Wait()
	sort.Slice(peopleRows, func(i, j int) bool { return peopleRows[i].Count > peopleRows[j].Count })

	topN := 15
	if len(peopleRows) < topN {
		topN = len(peopleRows)
	}
	topPeople := peopleRows[:topN]
	
	var sizedDone int
	gSize, gCtx := errgroup.WithContext(ctx)
	gSize.SetLimit(5)
	for i := range topPeople {
		idx := i
		gSize.Go(func() error {
			pr := &topPeople[idx]
			var bytes int64
			p := 1
			for {
				req := immich.SearchMetadataRequest{Page: p, Size: 1000, WithExif: true, PersonIDs: []string{pr.ID}}
				var res immich.SearchMetadataResponse
				if err := client.Do(gCtx, "POST", "/search/metadata", req, &res); err != nil {
					break
				}
				for _, item := range res.Assets.Items {
					if item.ExifInfo != nil {
						bytes += int64(item.ExifInfo.FileSizeInByte)
					}
				}
				if res.Assets.NextPage == "" || res.Assets.NextPage == "0" {
					break
				}
				p, _ = strconv.Atoi(res.Assets.NextPage)
			}
			
			albMu.Lock()
			pr.Bytes = bytes
			sizedDone++
			UpdateStatusDetail(fmt.Sprintf("%d/%d: %s", sizedDone, topN, pr.Name))
			albMu.Unlock()
			return nil
		})
	}
	gSize.Wait()

	// Disk
	var diskFolders []models.FolderEntry
	uploadDir := config.GetUploadDir()
	if _, err := os.Stat(uploadDir); err == nil {
		folderDefs := []struct {
			key, label, desc string
		}{
			{"upload", "Originals (upload)", "Original photos and videos"},
			{"library", "Originals (library)", "Storage-template library"},
			{"encoded-video", "Transcoded videos", "Re-encoded versions for streaming"},
			{"thumbs", "Thumbnails", "Generated thumbnails and previews"},
			{"backups", "Database backups", "Automatic PostgreSQL dumps"},
			{"profile", "Profile pictures", "User avatars"},
		}
		
		var keys []string
		for _, f := range folderDefs {
			keys = append(keys, f.key)
		}
		SetStatusPhase("Measuring disk", strings.Join(keys, ", "))
		
		var fMu sync.Mutex
		gF, _ := errgroup.WithContext(ctx)
		gF.SetLimit(len(folderDefs))
		for _, f := range folderDefs {
			def := f
			fullPath := filepath.Join(uploadDir, def.key)
			if _, err := os.Stat(fullPath); err == nil {
				gF.Go(func() error {
					var b, c int64
					filepath.WalkDir(fullPath, func(path string, d os.DirEntry, err error) error {
						if err == nil && !d.IsDir() {
							if info, e := d.Info(); e == nil {
								b += info.Size()
								c++
							}
						}
						return nil
					})
					fMu.Lock()
					diskFolders = append(diskFolders, models.FolderEntry{
						Key:   def.key,
						Label: def.label,
						Desc:  def.desc,
						Bytes: b,
						Files: c,
					})
					fMu.Unlock()
					return nil
				})
			}
		}
		gF.Wait()
		sort.Slice(diskFolders, func(i, j int) bool { return diskFolders[i].Bytes > diskFolders[j].Bytes })
	}

	// Prepare final
	data := &models.ReportData{
		Server: models.ServerInfo{URL: config.Get().ImmichURL, PublicURL: config.Get().PublicURL, Version: about.Version, AtlasVersion: models.AtlasVersion},
		Totals: totals,
		UsageByUser: func() []models.UserUsage {
			var u []models.UserUsage
			for _, us := range stats.UsageByUser {
				u = append(u, models.UserUsage{
					Name: us.UserName, Photos: us.Photos, Videos: us.Videos, Usage: us.Usage, Quota: us.QuotaSizeInBytes,
				})
			}
			return u
		}(),
		Storage: &models.StorageInfo{
			DiskUse: storage.DiskUse, DiskSize: storage.DiskSize, DiskAvailable: storage.DiskAvailable,
		},
		ByMonth:  mapToSortedValues(byMonth),
		ByYear:   mapToSortedValues(byYear),
		ByExt:    mapToSortedValuesByBytes(byExt),
		ByCamera: mapToSortedValuesByCount(byCamera, 15),
		Albums:   albums,
		People: func() []models.PersonEntry {
			if len(peopleRows) > 25 {
				return peopleRows[:25]
			}
			return peopleRows
		}(),
		TopVideos:   topVideos,
		DiskFolders: diskFolders,
	}

	return data, nil
}

func mapToSortedValues(m map[string]*models.StatEntry) []models.StatEntry {
	var res []models.StatEntry
	for _, v := range m {
		res = append(res, *v)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Key < res[j].Key })
	return res
}

func mapToSortedValuesByBytes(m map[string]*models.StatEntry) []models.StatEntry {
	var res []models.StatEntry
	for _, v := range m {
		res = append(res, *v)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Bytes > res[j].Bytes })
	return res
}

func mapToSortedValuesByCount(m map[string]*models.StatEntry, limit int) []models.StatEntry {
	var res []models.StatEntry
	for _, v := range m {
		res = append(res, *v)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Count > res[j].Count })
	if len(res) > limit {
		return res[:limit]
	}
	return res
}
