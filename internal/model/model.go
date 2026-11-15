package model

type Download struct {
	ID             string  `json:"id"`
	URL            string  `json:"url"`
	Stream         string  `json:"stream,omitempty"`
	Filename       string  `json:"filename"`
	Directory      string  `json:"directory"`
	Status         string  `json:"status"`
	Total          int64   `json:"total"`
	Completed      int64   `json:"completed"`
	Speed          float64 `json:"speed"`
	ETA            int64   `json:"eta"`
	Error          string  `json:"error"`
	ETag           string  `json:"etag"`
	LastModified   string  `json:"lastModified"`
	ExpectedSHA256 string  `json:"expectedSHA256"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

type Settings struct {
	DownloadDirectory      string `json:"downloadDirectory"`
	ConcurrentDownloads    int    `json:"concurrentDownloads"`
	ConnectionsPerDownload int    `json:"connectionsPerDownload"`
	Retries                int    `json:"retries"`
	TimeoutSeconds         int    `json:"timeoutSeconds"`
	SpeedLimit             int64  `json:"speedLimit"`
	MinimizeToTray         bool   `json:"minimizeToTray"`
	StartWithWindows       bool   `json:"startWithWindows"`
	Theme                  string `json:"theme"`
}

type AddRequest struct {
	URLs           []string `json:"urls"`
	Stream         string   `json:"stream,omitempty"`
	Directory      string   `json:"directory"`
	Filename       string   `json:"filename"`
	ExpectedSHA256 string   `json:"expectedSHA256"`
	StartPaused    bool     `json:"startPaused"`
}

type Segment struct {
	ID         string `json:"id"`
	DownloadID string `json:"downloadId"`
	Start      int64  `json:"start"`
	End        int64  `json:"end"`
	Completed  int64  `json:"completed"`
	Path       string `json:"path"`
}

type Event struct {
	Type      string     `json:"type"`
	Download  *Download  `json:"download,omitempty"`
	Downloads []Download `json:"downloads,omitempty"`
	Settings  *Settings  `json:"settings,omitempty"`
	Message   string     `json:"message,omitempty"`
}
