package engine

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/brokendownloader/flux/internal/model"
)

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func validateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, errors.New("URL inválida: usa http o https, sin credenciales en la URL")
	}
	if strings.ContainsAny(raw, "\x00\r\n") {
		return nil, errors.New("URL contiene caracteres de control")
	}
	u.Fragment = ""
	return u, nil
}
func validateHash(hash string) error {
	if hash == "" {
		return nil
	}
	b, err := hex.DecodeString(hash)
	if err != nil || len(b) != 32 {
		return errors.New("SHA-256 esperado debe tener 64 caracteres hexadecimales")
	}
	return nil
}

var deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\.|$)`)

func validFilename(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > 220 || strings.ContainsAny(name, "/\\<>:\"|?*\x00\r\n") || strings.TrimRight(name, " .") != name || deviceName.MatchString(name) {
		return errors.New("nombre de archivo inválido")
	}
	for _, r := range name {
		if r < 32 {
			return errors.New("nombre de archivo contiene caracteres de control")
		}
	}
	return nil
}
func safeDirectory(dir string, create bool) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("selecciona una carpeta de destino")
	}
	full, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(full, `\\`) || strings.HasPrefix(full, `//`) {
		return "", errors.New("selecciona una carpeta en una unidad local")
	}
	if err = checkAncestors(full); err != nil {
		return "", err
	}
	if create {
		if err = os.MkdirAll(full, 0700); err != nil {
			return "", err
		}
	}
	if err = checkAncestors(full); err != nil {
		return "", err
	}
	return filepath.Clean(full), nil
}
func checkAncestors(full string) error {
	for p := full; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("la ruta contiene un enlace simbólico: %s", p)
			}
			if !info.IsDir() {
				return fmt.Errorf("la ruta no es una carpeta: %s", p)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
	}
	return nil
}
func ownedFile(root, file string) error {
	rel, err := filepath.Rel(root, file)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return errors.New("archivo temporal fuera del directorio administrado")
	}
	if err = checkAncestors(filepath.Dir(file)); err != nil {
		return err
	}
	if st, err := os.Lstat(file); err == nil {
		if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return errors.New("archivo temporal no es un archivo regular")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}
func validateSettings(s model.Settings) error {
	if s.ConcurrentDownloads < 1 {
		return errors.New("las descargas simultáneas deben ser positivas")
	}
	if s.ConnectionsPerDownload < 1 {
		return errors.New("las conexiones por descarga deben ser positivas")
	}
	if s.Retries < 0 {
		return errors.New("los reintentos no pueden ser negativos")
	}
	if s.TimeoutSeconds < 1 || int64(s.TimeoutSeconds) > math.MaxInt64/1000000000 {
		return errors.New("el tiempo de espera debe ser positivo y representable")
	}
	if s.SpeedLimit < 0 {
		return errors.New("el límite de velocidad no puede ser negativo")
	}
	if s.Theme != "dark" && s.Theme != "light" && s.Theme != "system" {
		return errors.New("tema inválido")
	}
	_, err := safeDirectory(s.DownloadDirectory, false)
	return err
}
