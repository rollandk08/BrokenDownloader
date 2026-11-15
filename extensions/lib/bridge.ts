import { browser } from "wxt/browser";
export const HOST = "com.brokendownloader.bridge";
export type BrowserID =
  | "chrome"
  | "edge"
  | "firefox"
  | "brave"
  | "opera"
  | "opera-gx"
  | "vivaldi"
  | "chromium"
  | "other-chromium"
  | "other-firefox";
export const BROWSERS: [BrowserID, string][] = [
  ["chrome", "Chrome"],
  ["edge", "Edge"],
  ["firefox", "Firefox"],
  ["brave", "Brave"],
  ["opera", "Opera"],
  ["opera-gx", "Opera GX"],
  ["vivaldi", "Vivaldi"],
  ["chromium", "Chromium"],
  ["other-chromium", "Otro Chromium (manual)"],
  ["other-firefox", "Otro Firefox (manual)"],
];
export interface Settings {
  browserId: BrowserID;
  trackDownloads: boolean;
  directHandoff: boolean;
  excludedDomains: string[];
}
export const defaultSettings: Settings = {
  browserId: import.meta.env.BROWSER === "firefox" ? "firefox" : "chrome",
  trackDownloads: true,
  directHandoff: true,
  excludedDomains: [],
};
export async function settings(): Promise<Settings> {
  const v = (await browser.storage.local.get("settings")).settings;
  return { ...defaultSettings, ...(v && typeof v === "object" ? v : {}) };
}
export async function saveSettings(v: Settings) {
  await browser.storage.local.set({ settings: v });
}
export interface BridgeResponse<T = unknown> {
  version: 1;
  id: string;
  ok: boolean;
  result?: T;
  error?: string;
}
export async function nativeRequest<T = unknown>(
  operation:
    | "health"
    | "add"
    | "list"
    | "open"
    | "open.progress"
    | "hls.inspect"
    | "youtube.inspect"
    | "youtube.capture"
    | "action"
    | "browser.heartbeat"
    | "browser.downloads.sync",
  payload?: unknown,
): Promise<T> {
  const id = crypto.randomUUID();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(
      () => reject(new Error("El puente local no respondió en 12 segundos.")),
      12000,
    );
  });
  let r: BridgeResponse<T>;
  try {
    r = (await Promise.race([
      browser.runtime.sendNativeMessage(HOST, {
        version: 1,
        id,
        operation,
        ...(payload === undefined ? {} : { payload }),
      }),
      timeout,
    ])) as BridgeResponse<T>;
  } finally {
    if (timer) clearTimeout(timer);
  }
  if (!r || r.version !== 1 || r.id !== id || !r.ok)
    throw new Error(r?.error || "Respuesta inválida del puente.");
  return r.result as T;
}
export function httpURL(s: string): string | null {
  try {
    const u = new URL(s);
    if (
      !["http:", "https:"].includes(u.protocol) ||
      u.username ||
      u.password ||
      s.length > 16384
    )
      return null;
    return u.href;
  } catch {
    return null;
  }
}
export async function addURLs(urls: string[], pageUrl?: string, stream?: string, filename?: string) {
  const unique = [
    ...new Set(urls.map(httpURL).filter((s): s is string => !!s)),
  ].slice(0, 100);
  if (!unique.length) throw new Error("Selecciona un enlace HTTP o HTTPS.");
  const cfg = await settings();
  return nativeRequest("add", {
    urls: unique,
    source: "browser",
    browser: cfg.browserId,
    ...(stream ? { stream } : {}),
    ...(filename ? { filename } : {}),
    ...(pageUrl && httpURL(pageUrl) ? { pageUrl: httpURL(pageUrl) } : {}),
  });
}
export async function heartbeat() {
  const cfg = await settings();
  return nativeRequest("browser.heartbeat", {
    browserId: cfg.browserId,
    extensionId: browser.runtime.id,
    version: browser.runtime.getManifest().version,
  });
}
export function domainAllowed(raw: string, domains: string[]): boolean {
  try {
    const h = new URL(raw).hostname.toLowerCase();
    return domains.some((d) => h === d || h.endsWith("." + d));
  } catch {
    return false;
  }
}
