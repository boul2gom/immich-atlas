package immich

type ServerAbout struct {
	Version string `json:"version"`
}

type ServerStatistics struct {
	UsageByUser []struct {
		UserName       string `json:"userName"`
		Photos         int64  `json:"photos"`
		Videos         int64  `json:"videos"`
		Usage          int64  `json:"usage"`
		QuotaSizeInBytes int64  `json:"quotaSizeInBytes"`
	} `json:"usageByUser"`
}

type ServerStorage struct {
	DiskUse       string `json:"diskUse"`
	DiskSize      string `json:"diskSize"`
	DiskAvailable string `json:"diskAvailable"`
}

type SearchMetadataRequest struct {
	Page     int      `json:"page"`
	Size     int      `json:"size"`
	WithExif bool     `json:"withExif"`
	AlbumIDs []string `json:"albumIds,omitempty"`
	PersonIDs []string `json:"personIds,omitempty"`
}

type SearchMetadataResponse struct {
	Assets struct {
		Items    []Asset `json:"items"`
		NextPage string  `json:"nextPage"`
	} `json:"assets"`
}

type Asset struct {
	ID               string `json:"id"`
	OriginalFileName string `json:"originalFileName"`
	Type             string `json:"type"`
	IsFavorite       bool   `json:"isFavorite"`
	LocalDateTime    string `json:"localDateTime"`
	FileCreatedAt    string `json:"fileCreatedAt"`
	Duration         any    `json:"duration"` // string or float64
	ExifInfo         *Exif  `json:"exifInfo"`
}

type Exif struct {
	FileSizeInByte   float64 `json:"fileSizeInByte"` // Sometimes returned as string in older versions, but float64 covers JSON numbers
	Make             string  `json:"make"`
	Model            string  `json:"model"`
	DateTimeOriginal string  `json:"dateTimeOriginal"`
}

type Album struct {
	ID         string `json:"id"`
	AlbumName  string `json:"albumName"`
	AssetCount int64  `json:"assetCount"`
	Shared     bool   `json:"shared"`
}

type PeopleResponse struct {
	People      []Person `json:"people"`
	Total       int64    `json:"total"`
	HasNextPage bool     `json:"hasNextPage"`
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PersonStatistics struct {
	Assets int64 `json:"assets"`
}
