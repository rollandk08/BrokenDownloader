package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/brokendownloader/flux/internal/model"
)

type finalManifest struct {
	ID        string `json:"id"`
	Directory string `json:"directory"`
	Filename  string `json:"filename"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
}

func (e *Engine) writeFinalManifest(d *model.Download, hash string) error {
	dir := filepath.Join(e.tempRoot, d.ID)
	if _, err := safeDirectory(dir, true); err != nil {
		return err
	}
	name := filepath.Join(dir, "final.json")
	if err := ownedFile(e.tempRoot, name); err != nil {
		return err
	}
	raw, err := json.Marshal(finalManifest{ID: d.ID, Directory: d.Directory, Filename: d.Filename, Size: d.Total, SHA256: hash})
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "final.json.new")
	if err = ownedFile(e.tempRoot, tmp); err != nil {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = os.Lstat(name); err == nil {
		if err = os.Remove(name); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return publishFile(tmp, name)
}
func (e *Engine) recoverPublished(ctx context.Context, d *model.Download) (bool, error) {
	marker := filepath.Join(e.tempRoot, d.ID, "final.json")
	if err := ownedFile(e.tempRoot, marker); err != nil {
		return false, err
	}
	f, err := os.Open(marker)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, 8193))
	f.Close()
	if err != nil {
		return false, err
	}
	if len(raw) > 8192 {
		return false, errors.New("manifiesto de finalización inválido")
	}
	var m finalManifest
	if err = json.Unmarshal(raw, &m); err != nil {
		return false, err
	}
	if m.ID != d.ID || m.Directory != d.Directory || m.Filename != d.Filename || m.Size < 0 || validateHash(m.SHA256) != nil || m.SHA256 == "" {
		return false, errors.New("manifiesto de finalización no corresponde a la descarga")
	}
	name := filepath.Join(d.Directory, d.Filename)
	if err = ownedFile(d.Directory, name); err != nil {
		return false, err
	}
	in, err := os.Open(name)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer in.Close()
	h := sha256.New()
	buf := make([]byte, 128*1024)
	var size int64
	for {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			size += int64(n)
			h.Write(buf[:n])
		}
		if rerr != nil {
			if rerr != io.EOF {
				return false, rerr
			}
			break
		}
	}
	if size != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return false, errors.New("el archivo publicado difiere del ensamblado confirmado; no se modificó")
	}
	if d.ExpectedSHA256 != "" && m.SHA256 != d.ExpectedSHA256 {
		return false, errors.New("SHA-256 de finalización no coincide")
	}
	d.Total = size
	d.Completed = size
	return true, nil
}
