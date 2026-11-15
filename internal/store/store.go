package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/brokendownloader/flux/internal/model"
	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	for _, p := range []string{"PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL"} {
		if _, err = db.Exec(p); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err = s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) DB() *sql.DB  { return s.db }
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const schema = `
CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY,applied_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS downloads(
 id TEXT PRIMARY KEY,url TEXT NOT NULL,filename TEXT NOT NULL,directory TEXT NOT NULL,destination_key TEXT NOT NULL UNIQUE,
 status TEXT NOT NULL,total INTEGER NOT NULL DEFAULT -1,completed INTEGER NOT NULL DEFAULT 0,speed REAL NOT NULL DEFAULT 0,eta INTEGER NOT NULL DEFAULT -1,
 error TEXT NOT NULL DEFAULT '',etag TEXT NOT NULL DEFAULT '',last_modified TEXT NOT NULL DEFAULT '',expected_sha256 TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL,updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS download_segments(id TEXT PRIMARY KEY,download_id TEXT NOT NULL REFERENCES downloads(id) ON DELETE CASCADE,start INTEGER NOT NULL,end INTEGER NOT NULL,completed INTEGER NOT NULL DEFAULT 0,path TEXT NOT NULL,UNIQUE(download_id,start));
CREATE TABLE IF NOT EXISTS queues(id TEXT PRIMARY KEY,name TEXT NOT NULL,concurrency INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS queue_items(queue_id TEXT NOT NULL REFERENCES queues(id) ON DELETE CASCADE,download_id TEXT NOT NULL REFERENCES downloads(id) ON DELETE CASCADE,position INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(queue_id,download_id));
CREATE TABLE IF NOT EXISTS schedules(id TEXT PRIMARY KEY,queue_id TEXT REFERENCES queues(id) ON DELETE CASCADE,name TEXT NOT NULL DEFAULT '',enabled INTEGER NOT NULL DEFAULT 1,kind TEXT NOT NULL DEFAULT 'once',start_at TEXT NOT NULL DEFAULT '',end_at TEXT NOT NULL DEFAULT '',days TEXT NOT NULL DEFAULT '',timezone TEXT NOT NULL DEFAULT 'America/Lima',last_run_at TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS app_settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS download_events(id INTEGER PRIMARY KEY AUTOINCREMENT,download_id TEXT,event_type TEXT NOT NULL,message TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS browser_integrations(id TEXT PRIMARY KEY,browser TEXT NOT NULL,enabled INTEGER NOT NULL DEFAULT 0,status TEXT NOT NULL DEFAULT 'not_installed',updated_at TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_download_status ON downloads(status);
CREATE INDEX IF NOT EXISTS idx_segment_download ON download_segments(download_id);
INSERT OR IGNORE INTO schema_migrations(version,applied_at) VALUES(1,strftime('%Y-%m-%dT%H:%M:%fZ','now'));
`
	if _, err = tx.Exec(schema); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil {
		return err
	}
	if version < 2 {
		if _, err = tx.Exec(`ALTER TABLE downloads ADD COLUMN stream TEXT NOT NULL DEFAULT '';
INSERT INTO schema_migrations(version,applied_at) VALUES(2,strftime('%Y-%m-%dT%H:%M:%fZ','now'));`); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS browser_download_history (
 browser TEXT NOT NULL, profile TEXT NOT NULL, item_id INTEGER NOT NULL, started_at TEXT NOT NULL,
 filename TEXT NOT NULL, completed INTEGER NOT NULL, total INTEGER NOT NULL, recorded_at INTEGER NOT NULL,
 PRIMARY KEY(browser,profile,item_id,started_at));
CREATE INDEX IF NOT EXISTS idx_browser_download_history_recent ON browser_download_history(recorded_at DESC);
INSERT INTO schema_migrations(version,applied_at) VALUES(3,strftime('%Y-%m-%dT%H:%M:%fZ','now'));`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const columns = `id,url,filename,directory,status,total,completed,speed,eta,error,etag,last_modified,expected_sha256,created_at,updated_at,stream`

type scanner interface{ Scan(...any) error }

func scan(r scanner) (model.Download, error) {
	var d model.Download
	err := r.Scan(&d.ID, &d.URL, &d.Filename, &d.Directory, &d.Status, &d.Total, &d.Completed, &d.Speed, &d.ETA, &d.Error, &d.ETag, &d.LastModified, &d.ExpectedSHA256, &d.CreatedAt, &d.UpdatedAt, &d.Stream)
	return d, err
}
func (s *Store) List() ([]model.Download, error) {
	rows, err := s.db.Query("SELECT " + columns + " FROM downloads ORDER BY created_at DESC,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Download{}
	for rows.Next() {
		d, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) Get(id string) (model.Download, error) {
	return scan(s.db.QueryRow("SELECT "+columns+" FROM downloads WHERE id=?", id))
}
func destination(d *model.Download) string {
	return strings.ToLower(filepath.Clean(filepath.Join(d.Directory, d.Filename)))
}
func (s *Store) Save(d *model.Download) error {
	d.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if d.CreatedAt == "" {
		d.CreatedAt = d.UpdatedAt
	}
	_, err := s.db.Exec(`INSERT INTO downloads(id,url,filename,directory,destination_key,status,total,completed,speed,eta,error,etag,last_modified,expected_sha256,created_at,updated_at,stream) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET url=excluded.url,filename=excluded.filename,directory=excluded.directory,destination_key=excluded.destination_key,status=excluded.status,total=excluded.total,completed=excluded.completed,speed=excluded.speed,eta=excluded.eta,error=excluded.error,etag=excluded.etag,last_modified=excluded.last_modified,expected_sha256=excluded.expected_sha256,updated_at=excluded.updated_at,stream=excluded.stream`, d.ID, d.URL, d.Filename, d.Directory, destination(d), d.Status, d.Total, d.Completed, d.Speed, d.ETA, d.Error, d.ETag, d.LastModified, d.ExpectedSHA256, d.CreatedAt, d.UpdatedAt, d.Stream)
	if err != nil {
		return fmt.Errorf("guardar descarga: %w", err)
	}
	return nil
}
func (s *Store) Delete(id string) error {
	_, err := s.db.Exec("DELETE FROM downloads WHERE id=?", id)
	return err
}
func (s *Store) Segments(id string) ([]model.Segment, error) {
	rows, err := s.db.Query("SELECT id,download_id,start,end,completed,path FROM download_segments WHERE download_id=? ORDER BY start", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Segment{}
	for rows.Next() {
		var x model.Segment
		if err = rows.Scan(&x.ID, &x.DownloadID, &x.Start, &x.End, &x.Completed, &x.Path); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s *Store) ReplaceSegments(id string, download_segments []model.Segment) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM download_segments WHERE download_id=?", id); err != nil {
		return err
	}
	for _, x := range download_segments {
		if _, err = tx.Exec("INSERT INTO download_segments(id,download_id,start,end,completed,path) VALUES(?,?,?,?,?,?)", x.ID, x.DownloadID, x.Start, x.End, x.Completed, x.Path); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) SaveSegment(x model.Segment) error {
	_, err := s.db.Exec("UPDATE download_segments SET completed=? WHERE id=? AND download_id=?", x.Completed, x.ID, x.DownloadID)
	return err
}
func (s *Store) Settings() (model.Settings, error) {
	var out model.Settings
	var raw string
	err := s.db.QueryRow("SELECT value FROM app_settings WHERE key='application'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Settings{DownloadDirectory: defaultDownloadDirectory(), ConcurrentDownloads: 3, ConnectionsPerDownload: 4, Retries: 3, TimeoutSeconds: 30, Theme: "dark"}, nil
	}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal([]byte(raw), &out)
	return out, err
}
func (s *Store) SaveSettings(app_settings model.Settings) error {
	raw, err := json.Marshal(app_settings)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO app_settings(key,value) VALUES('application',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", string(raw))
	return err
}
func (s *Store) Event(id, kind, message string) error {
	_, err := s.db.Exec("INSERT INTO download_events(download_id,event_type,message,created_at) VALUES(?,?,?,?)", id, kind, message, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}
