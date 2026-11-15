import { browser } from "wxt/browser";
import { nativeRequest } from "./bridge";

type CapturedRequest = { url: string; body: string; videoId: string; at: number };
const requests = new Map<string, CapturedRequest>();
const lifetime = 5 * 60_000;
const capturePrefix = "youtube-playback-";
const captureKey = (tabId: number, id: string) => `${capturePrefix}${tabId}:${id}`;
function mediaID(raw: string) {
  try { return new URL(raw).searchParams.get("id") || ""; } catch { return ""; }
}

export async function pruneYouTubeCaptures(clear = false) {
  for (const [tab, request] of requests) {
    if (clear || Date.now() - request.at > lifetime) requests.delete(tab);
  }
  const session = browser.storage.session;
  if (!session) return;
  const all = await session.get(null);
  const expired = Object.entries(all).filter(([key, value]) =>
    key.startsWith(capturePrefix) && (clear || Date.now() - (value as CapturedRequest).at > lifetime));
  if (expired.length) await session.remove(expired.map(([key]) => key));
}
export function youtubeVideo(raw: string): string | undefined {
  try {
    const u = new URL(raw);
    if (u.protocol !== "https:" || !["www.youtube.com", "youtube.com", "m.youtube.com"].includes(u.hostname)) return;
    const id = u.pathname === "/watch" ? u.searchParams.get("v") : u.pathname.startsWith("/shorts/") ? u.pathname.slice(8) : "";
    return id && /^[\w-]{11}$/.test(id) ? id : undefined;
  } catch { return; }
}
export function startYouTubeCapture() {
  const pending = new Map<string, { body: string; url: string; tabId: number; at: number; video: Promise<string | undefined> }>();
  let listening = false;
  const receive = (details: Browser.webRequest.OnBeforeRequestDetails): undefined => {
    if (details.method !== "POST" || details.tabId < 0 || !details.requestBody?.raw) return;
    const source = details.initiator || (details as { originUrl?: string }).originUrl;
    if (source && !/^https:\/\/(www\.|m\.)?youtube\.com(?:\/|$)/.test(source)) return;
    const u = new URL(details.url);
    if (u.protocol !== "https:" || !u.hostname.endsWith(".googlevideo.com") || u.pathname !== "/videoplayback" || u.searchParams.get("sabr") !== "1") return;
    const parts = details.requestBody.raw;
    if (parts.some(p => !p.bytes)) return;
    const size = parts.reduce((n, p) => n + (p.bytes?.byteLength || 0), 0);
    if (!size || size > 128 * 1024) return;
    const bytes = new Uint8Array(size);
    let offset = 0;
    for (const p of parts) { const part = new Uint8Array(p.bytes!); bytes.set(part, offset); offset += part.length; }
    let binary = "";
    for (let i = 0; i < bytes.length; i += 4096) binary += String.fromCharCode(...bytes.subarray(i, i + 4096));
    if (pending.size >= 32) pending.delete(pending.keys().next().value!);
    pending.set(details.requestId, { url: details.url, body: btoa(binary), tabId: details.tabId, at: Date.now(),
      video: browser.tabs.get(details.tabId).then(tab => youtubeVideo(tab.url || ""), () => undefined),
    });
    return undefined;
  };
  const completed = (details: Browser.webRequest.OnCompletedDetails) => {
    const captured = pending.get(details.requestId);
    pending.delete(details.requestId);
    if (!captured || details.statusCode !== 200 || details.url !== captured.url) return;
    void (async () => {
      const videoId = await captured.video;
      if (!videoId) return;
      const streamID = mediaID(captured.url);
      const keys = [
        streamID ? captureKey(captured.tabId, "stream:" + streamID) : "",
        videoId ? captureKey(captured.tabId, "video:" + videoId) : "",
      ].filter(Boolean);
      const request: CapturedRequest = { url: captured.url, body: captured.body, videoId, at: captured.at };
      for (const key of keys) {
        if ((requests.get(key)?.at ?? 0) >= request.at) continue;
        if (!requests.has(key) && requests.size >= 32) requests.delete(requests.keys().next().value!);
        requests.set(key, request);
        await browser.storage.session?.set({ [key]: request });
      }
    })().catch(() => {});
  };
  const failed = (details: Browser.webRequest.OnErrorOccurredDetails) => { pending.delete(details.requestId); };
  function register() {
    if (listening || !browser.webRequest) return;
    const filter = { urls: ["https://*.googlevideo.com/*"] };
    try {
      browser.webRequest.onBeforeRequest.addListener(receive, filter, ["requestBody"]);
      browser.webRequest.onCompleted.addListener(completed, filter);
      browser.webRequest.onErrorOccurred.addListener(failed, filter);
      listening = true;
    } catch {
      // Some browsers expose the API before granting the optional permission.
    }
  }
  browser.permissions.onAdded.addListener(register);
  browser.permissions.onRemoved.addListener(() => {
    pending.clear();
    void pruneYouTubeCaptures(true).catch(() => {});
  });
  function clearTab(id: number) {
    for (const [key, request] of pending) if (request.tabId === id) pending.delete(key);
    const prefix = `${capturePrefix}${id}:`;
    for (const key of requests.keys()) if (key.startsWith(prefix)) requests.delete(key);
    void browser.storage.session?.get(null).then(entries =>
      browser.storage.session.remove(Object.keys(entries).filter(key => key.startsWith(prefix)))
    ).catch(() => {});
  }
  browser.tabs.onRemoved.addListener(clearTab);
  // In-page YouTube navigation can start a request before tabs.onUpdated fires.
  // Keep those requests and match them against the current player instead.
  // Register during initial worker execution so the next request can wake it.
  register();
}

async function readPlayer(tabId: number) {
  const result = await browser.scripting.executeScript({
    target: { tabId }, world: "MAIN",
    func: () => {
      const player = document.querySelector("#movie_player") as (Element & { getPlayerResponse?: () => any }) | null;
      const response = player?.getPlayerResponse?.();
      if (!response || response.playabilityStatus?.status !== "OK" || response.videoDetails?.isLiveContent)
        return null;
      return {
        videoId: String(response.videoDetails?.videoId || ""),
        streamURL: String(response.streamingData?.serverAbrStreamingUrl || ""),
        formats: (response.streamingData?.adaptiveFormats || []).slice(0, 200).map((f: any) => ({
          itag: Number(f.itag), lastModified: String(f.lastModified || "0"), xtags: String(f.xtags || ""),
          mimeType: String(f.mimeType || ""), qualityLabel: String(f.qualityLabel || ""),
          bitrate: Number(f.bitrate || 0), width: Number(f.width || 0), height: Number(f.height || 0), fps: Number(f.fps || 0),
        })),
      };
    },
  });
  return result[0]?.result;
}

export async function inspectYouTubeTab(tabId: number, page: string) {
  const id = youtubeVideo(page);
  if (!id) throw new Error("Selecciona un video de YouTube.");
  const origin = new URL(page).origin;
  const deadline = Date.now() + 5500;
  let metadata: Awaited<ReturnType<typeof readPlayer>>;
  let sawVideo = false;
  while (Date.now() < deadline) {
    const current = await browser.tabs.get(tabId);
    if (!current.url || new URL(current.url).origin !== origin) throw new Error("La pestaña cambió de sitio.");
    if (youtubeVideo(current.url) !== id) {
      if (sawVideo) throw new Error("La pestaña cambió de video.");
      await new Promise(resolve => setTimeout(resolve, 350));
      continue;
    }
    sawVideo = true;
    if (metadata?.videoId !== id || !metadata.formats.length) metadata = await readPlayer(tabId);
    if (metadata?.videoId === id && metadata.formats.length) {
      const streamID = mediaID(metadata.streamURL);
      const key = captureKey(tabId, streamID ? "stream:" + streamID : "video:" + id);
      const saved = await browser.storage.session?.get(key);
      const request = requests.get(key) ?? (saved?.[key] as CapturedRequest | undefined);
      if (request && Date.now() - request.at <= lifetime && (streamID ? mediaID(request.url) === streamID : request.videoId === id)) {
        return nativeRequest("youtube.capture", { videoId: id, formats: metadata.formats, url: request.url, body: request.body, userAgent: navigator.userAgent });
      }
    }
    await new Promise(resolve => setTimeout(resolve, 350));
  }
  if (!sawVideo) throw new Error("La pestaña todavía está cambiando de video. Abre de nuevo el selector.");
  if (metadata?.videoId !== id || !metadata.formats.length)
    throw new Error("El reproductor todavía no publica formatos compatibles para este video.");
  throw new Error("YouTube todavía no ha enviado una pista compatible. Vuelve a abrir el selector cuando el video haya empezado.");
}
