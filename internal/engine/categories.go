package engine

import (
	"path/filepath"
	"strings"
)

// DirectFile is an ordinary HTTP transfer expected to return a file rather than a web page.
const DirectFile = "direct-file"

func downloadCategory(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".bz2", ".xz", ".tgz", ".zst":
		return "Comprimidos"
	case ".mp4", ".webm", ".mkv", ".mov", ".avi", ".m4v", ".ogv", ".ts", ".mpeg", ".mpg":
		return "Videos"
	case ".exe", ".msi", ".msix", ".msixbundle", ".appx", ".appxbundle", ".iso", ".apk", ".dmg", ".deb", ".rpm":
		return "Programas"
	case ".mp3", ".m4a", ".aac", ".flac", ".wav", ".opus", ".oga", ".ogg":
		return "Audios"
	case ".pdf", ".doc", ".docx", ".odt", ".xls", ".xlsx", ".csv", ".ods", ".ppt", ".pptx", ".odp", ".txt", ".rtf", ".epub":
		return "Documentos"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg", ".ico", ".avif", ".tiff":
		return "Imagenes"
	default:
		return "Otros"
	}
}
