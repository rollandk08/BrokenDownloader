package store

import (
	"time"

	"github.com/brokendownloader/flux/internal/model"
)

func (s *Store) RecordBrowserDownloads(group model.BrowserDownloadsSync) error {
	for _, item := range group.Items {
		if item.Status != "complete" || item.StartedAt == "" {
			continue
		}
		_, err := s.db.Exec(`INSERT OR IGNORE INTO browser_download_history
 (browser,profile,item_id,started_at,filename,completed,total,recorded_at) VALUES (?,?,?,?,?,?,?,?)`,
			group.Browser, group.Profile, item.ID, item.StartedAt, item.Filename, item.Completed, item.Total, time.Now().UnixMilli())
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) BrowserDownloadHistory() ([]model.BrowserDownloadsSync, error) {
	rows, err := s.db.Query(`SELECT browser,profile,item_id,started_at,filename,completed,total FROM browser_download_history ORDER BY recorded_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []model.BrowserDownloadsSync{}
	positions := map[string]int{}
	for rows.Next() {
		var browser, profile string
		item := model.BrowserDownload{Status: "complete"}
		if err := rows.Scan(&browser, &profile, &item.ID, &item.StartedAt, &item.Filename, &item.Completed, &item.Total); err != nil {
			return nil, err
		}
		key := browser + "/" + profile
		idx, exists := positions[key]
		if !exists {
			idx = len(result)
			positions[key] = idx
			result = append(result, model.BrowserDownloadsSync{Browser: browser, Profile: profile})
		}
		result[idx].Items = append(result[idx].Items, item)
	}
	return result, rows.Err()
}
