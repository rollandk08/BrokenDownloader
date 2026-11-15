import { browser } from "wxt/browser";
import { domainAllowed, nativeRequest, settings } from "./bridge";

type Action = { id: number; action: "pause" | "resume" | "cancel" };

function status(item: Browser.downloads.DownloadItem) {
  if (item.state === "complete") return "complete";
  if (item.danger && item.danger !== "safe" && item.danger !== "accepted") return "review";
  if (item.state === "interrupted") return "interrupted";
  return item.paused ? "paused" : "active";
}

// The browser keeps the original transfer, including redirects, authentication
// and security checks. Send only the information needed to manage that item.
export function startBrowserDownloads() {
  const downloads = browser.downloads;
  if (!downloads) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let running = false;
  let pending = false;
  let firstNewDownload: string | undefined;

  function schedule(delay = 150) {
    clearTimeout(timer);
    timer = setTimeout(() => { void sync(); }, delay);
  }

  async function sync() {
    if (running) { pending = true; return; }
    running = true;
    let active = false;
    try {
      const cfg = await settings();
      const key = "browserDownloadTracking";
      const saved = (await browser.storage.local.get(key))[key] as { profile: string; since: string } | undefined;
      if (!saved && !cfg.trackDownloads) return;
      const tracking = saved ?? { profile: crypto.randomUUID(), since: firstNewDownload ?? new Date().toISOString() };
      if (!saved) await browser.storage.local.set({ [key]: tracking });
      const recent = cfg.trackDownloads ? await downloads.search({ startedAfter: tracking.since, orderBy: ["-startTime"], limit: 40 }) : [];
      const visible = recent.filter(item => !item.incognito && ![item.url, item.finalUrl, item.referrer].some(url => url && domainAllowed(url, cfg.excludedDomains)));
      const items = visible.map(item => ({
        id: item.id,
        filename: (item.filename.split(/[\\/]/).pop() || "Archivo del navegador").slice(0, 255),
        status: status(item),
        completed: Math.max(0, item.bytesReceived || 0),
        total: Math.max(-1, item.totalBytes ?? -1),
        startedAt: item.startTime,
      }));
      active = items.some(item => item.status === "active" || item.status === "paused");
      const actions = await nativeRequest<Action[]>("browser.downloads.sync", { browser: cfg.browserId, profile: tracking.profile, items });
      for (const command of actions ?? []) {
        const item = visible.find(value => value.id === command.id);
        if (!item) continue;
        const [current] = await downloads.search({ id: item.id });
        if (!current || current.startTime !== item.startTime || current.incognito) continue;
        try {
          if (command.action === "pause" && status(current) === "active") await downloads.pause(current.id);
          if (command.action === "resume" && status(current) === "paused") await downloads.resume(current.id);
          if (command.action === "cancel" && ["active", "paused"].includes(status(current))) await downloads.cancel(current.id);
        } catch { /* The next snapshot reflects the browser's actual state. */ }
      }
    } catch { /* An unavailable bridge must not interfere with browser transfers. */ }
    finally {
      running = false;
      if (pending) { pending = false; schedule(); }
      else if (active) schedule(5000);
    }
  }

  downloads.onCreated.addListener(item => {
    if (!item.incognito) {
      firstNewDownload ??= new Date(Date.parse(item.startTime) - 1).toISOString();
    }
    schedule();
  });
  downloads.onChanged.addListener(() => schedule());
  downloads.onErased.addListener(() => schedule());
  browser.storage.onChanged.addListener((changes, area) => {
    if (area === "local" && changes.settings) schedule();
  });
  browser.alarms.onAlarm.addListener(alarm => { if (alarm.name === "flux-heartbeat") schedule(); });
  schedule(0);
}
