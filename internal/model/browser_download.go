package model

type BrowserDownload struct {
	ID        int    `json:"id"`
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Completed int64  `json:"completed"`
	Total     int64  `json:"total"`
	StartedAt string `json:"startedAt,omitempty"`
}

type BrowserDownloadsSync struct {
	Browser string            `json:"browser"`
	Profile string            `json:"profile"`
	Items   []BrowserDownload `json:"items"`
}

type BrowserDownloadAction struct {
	ID     int    `json:"id"`
	Action string `json:"action"`
}
