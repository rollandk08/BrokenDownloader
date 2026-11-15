const fileSuffix = /\.(zip|rar|7z|tar|gz|bz2|xz|tgz|zst|exe|msi|msix|msixbundle|appx|appxbundle|iso|apk|dmg|deb|rpm|pdf|docx?|odt|xlsx?|csv|ods|pptx?|odp|txt|rtf|epub|mp4|webm|mkv|mov|avi|m4v|ogv|mpeg|mpg|mp3|m4a|aac|flac|wav|opus|ogg|png|jpe?g|webp|gif|bmp|svg|ico|avif|tiff)$/i;

export function directFileName(raw: string, declared = "") {
  try {
    const url = new URL(raw);
    if (url.protocol !== "https:" || url.username || url.password || raw.length > 16384) return;
    const name = declared || decodeURIComponent(url.pathname.split("/").at(-1) || "");
    if (name.length <= 160 && !/[<>:"/\\|?*\x00-\x1f]/.test(name) && fileSuffix.test(name)) return name;
  } catch { /* Leave non-file links and malformed URLs in the browser. */ }
}

export function guardedDownload(label: string) {
  return /download anyway|download at your own risk|detected as malicious|could harm your|descargar de todos modos|descarga bajo tu propio riesgo|detectado como malicioso|puede dañar/i.test(label);
}
