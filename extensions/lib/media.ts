const extensions: Record<string, string> = {
  mp4: "MP4", m4v: "M4V", webm: "WebM", ogv: "Ogg", mov: "MOV",
  mp3: "MP3", m4a: "M4A", aac: "AAC", wav: "WAV", flac: "FLAC", oga: "Ogg", ogg: "Ogg", opus: "Opus",
};
const mimeTypes: Record<string, string> = {
  "video/mp4": "MP4", "video/webm": "WebM", "video/ogg": "Ogg", "video/quicktime": "MOV",
  "audio/mpeg": "MP3", "audio/mp4": "M4A", "audio/aac": "AAC", "audio/webm": "WebM",
  "audio/ogg": "Ogg", "audio/opus": "Opus", "audio/wav": "WAV", "audio/x-wav": "WAV", "audio/flac": "FLAC",
};

export function mediaFile(raw: string, base: string, type = "") {
  if (!raw || raw.length > 16384) return null;
  try {
    const url = new URL(raw, base);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password) return null;
    const mime = (type.split(";")[0] ?? "").trim().toLowerCase();
    if (/mpegurl|dash\+xml|smoothstreaming/.test(mime) ||
        /\.(m3u8|m3u|mpd|ism|isml|m4s|ts|cmfv|cmfa)(\/|$)/i.test(url.pathname)) return null;
    const ext = url.pathname.match(/\.([a-z0-9]+)$/i)?.[1]?.toLowerCase() || "";
    const format = Object.hasOwn(mimeTypes, mime) ? mimeTypes[mime] : Object.hasOwn(extensions, ext) ? extensions[ext] : "";
    if (!format) return null;
    url.hash = "";
    return { url: url.href, format };
  } catch {
    return null;
  }
}

export function videoResolution(width?: number, height?: number, declared?: string | null) {
  if (width && height && Number.isInteger(width) && Number.isInteger(height) && width > 0 && height > 0)
    return `${width} × ${height}`;
  return declared?.trim().match(/^\d{2,5}p$|^\d{2,5}\s*[x×]\s*\d{2,5}$/i)?.[0] || "";
}

export function hlsManifest(raw: string, base: string, type = "") {
  if (!raw || raw.length > 16384) return null;
  try {
    const url = new URL(raw, base);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password) return null;
    if (!/\.m3u8$/i.test(url.pathname) && !/^(application|audio)\/(vnd\.apple\.mpegurl|x-mpegurl|mpegurl)(?:;|$)/i.test(type))
      return null;
    url.hash = "";
    return url.href;
  } catch {
    return null;
  }
}
