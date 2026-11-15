package main

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/brokendownloader/flux/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type progressVisibility struct {
	seen       map[string]bool
	finishedAt time.Time
}

func (p *progressVisibility) update(window *application.WebviewWindow, raw []byte, now time.Time) {
	var snapshot struct {
		Downloads []model.Download `json:"downloads"`
	}
	if json.Unmarshal(raw, &snapshot) != nil {
		return
	}
	seen := make(map[string]bool)
	show, active := false, false
	for _, item := range snapshot.Downloads {
		if item.Stream != "direct-file" {
			continue
		}
		key := "direct/" + item.ID
		seen[key] = true
		ongoing := slices.Contains([]string{"queued", "probing", "downloading", "retrying", "assembling", "verifying", "paused"}, item.Status)
		active = active || ongoing
		started, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
		recent := err == nil && now.Sub(started) >= 0 && now.Sub(started) < 12*time.Second
		if !p.seen[key] && (ongoing || recent) {
			show = true
		}
	}
	p.seen = seen
	if show {
		window.Show()
		p.finishedAt = time.Time{}
	}
	if active || !window.IsVisible() {
		p.finishedAt = time.Time{}
		return
	}
	if p.finishedAt.IsZero() {
		p.finishedAt = now
	}
	if now.Sub(p.finishedAt) >= 5*time.Second {
		window.Hide()
		p.finishedAt = time.Time{}
	}
}
