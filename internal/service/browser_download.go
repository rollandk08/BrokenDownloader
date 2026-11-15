package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/brokendownloader/flux/internal/model"
)

type browserDownloads struct {
	model.BrowserDownloadsSync
	lastSeen time.Time
	actions  []model.BrowserDownloadAction
}

func (s *Service) syncBrowserDownloads(raw json.RawMessage) (any, error) {
	var sync model.BrowserDownloadsSync
	if err := decode(raw, &sync); err != nil {
		return nil, err
	}
	if len(sync.Profile) != 36 || len(sync.Items) > 40 {
		return nil, errors.New("lista de descargas del navegador inválida")
	}
	for _, item := range sync.Items {
		if item.StartedAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, item.StartedAt); err != nil {
				return nil, errors.New("fecha de descarga inválida")
			}
		}
		if item.ID < 0 || len(item.Filename) > 1024 || strings.ContainsAny(item.Filename, "/\\\x00") || item.Completed < 0 || item.Total < -1 || !slices.Contains([]string{"active", "paused", "complete", "interrupted", "review"}, item.Status) {
			return nil, errors.New("descarga del navegador inválida")
		}
	}
	if s.Store != nil {
		if err := s.Store.RecordBrowserDownloads(sync); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, current := range s.browserTransfers {
		if time.Since(current.lastSeen) > 3*time.Minute {
			delete(s.browserTransfers, key)
		}
	}
	key := sync.Browser + "/" + sync.Profile
	previous := s.browserTransfers[key]
	if previous == nil && len(s.browserTransfers) >= 32 {
		return nil, errors.New("demasiados perfiles de navegador activos")
	}
	actions := []model.BrowserDownloadAction{}
	if previous != nil && time.Since(previous.lastSeen) <= 15*time.Second {
		actions = append(actions, previous.actions...)
	}
	s.browserTransfers[key] = &browserDownloads{BrowserDownloadsSync: sync, lastSeen: time.Now()}
	return actions, nil
}

func (s *Service) browserDownloadsSnapshot() []model.BrowserDownloadsSync {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []model.BrowserDownloadsSync{}
	for _, current := range s.browserTransfers {
		if time.Since(current.lastSeen) <= 3*time.Minute && len(current.Items) > 0 {
			result = append(result, current.BrowserDownloadsSync)
		}
	}
	return result
}

func (s *Service) requestBrowserDownloadAction(raw json.RawMessage) error {
	var request struct {
		Browser string `json:"browser"`
		Profile string `json:"profile"`
		model.BrowserDownloadAction
	}
	if err := decode(raw, &request); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.browserTransfers[request.Browser+"/"+request.Profile]
	if current == nil || time.Since(current.lastSeen) > 15*time.Second {
		return errors.New("el navegador no está sincronizando esta transferencia")
	}
	for _, item := range current.Items {
		if item.ID != request.ID {
			continue
		}
		allowed := request.Action == "pause" && item.Status == "active" || request.Action == "resume" && item.Status == "paused" || request.Action == "cancel" && (item.Status == "active" || item.Status == "paused")
		if !allowed {
			break
		}
		for _, pending := range current.actions {
			if pending.ID == request.ID {
				return errors.New("ya hay una acción pendiente para este archivo")
			}
		}
		current.actions = append(current.actions, request.BrowserDownloadAction)
		return nil
	}
	return errors.New("esta acción no está disponible para la descarga")
}
