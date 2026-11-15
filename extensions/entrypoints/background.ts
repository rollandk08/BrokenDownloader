import { browser } from "wxt/browser";
import { startBrowserDownloads } from "../lib/browser-downloads";
import { directFileName } from "../lib/direct-file";
import { startYouTubeCapture, inspectYouTubeTab, pruneYouTubeCaptures, youtubeVideo } from "../lib/youtube";
import {
  addURLs,
  domainAllowed,
  heartbeat,
  httpURL,
  nativeRequest,
  settings,
} from "../lib/bridge";

export default defineBackground(() => {
  startYouTubeCapture();
  startBrowserDownloads();
  browser.runtime.onMessage.addListener((message, sender, reply) => {
    if (!["media-download", "hls-inspect", "youtube-inspect", "direct-file"].includes(message?.type) || sender.id !== browser.runtime.id || typeof message.url !== "string")
      return;
    const tabId = sender.tab?.id;
    if (tabId === undefined || sender.frameId !== 0) return;
    const url = httpURL(message.url);
    if (!url) return;
    void (async () => {
      try {
        const senderPage = sender.url && httpURL(sender.url);
        if (!senderPage) throw new Error("La pestaña no está disponible.");
        const site = new URL(senderPage);
        const tab = await browser.tabs.get(tabId);
        const page = tab.url && httpURL(tab.url);
        if (!page || new URL(page).origin !== site.origin)
          throw new Error("La pestaña cambió de sitio. Abre de nuevo el selector.");
        if (!await browser.permissions.contains({ origins: [`${site.protocol}//${site.hostname}/*`] }))
          throw new Error("Permite el acceso a sitios de BrokenDownloader en los ajustes del navegador.");
        if (message.type === "direct-file") {
          const cfg = await settings();
          const filename = typeof message.filename === "string" && directFileName(url, message.filename);
          if (!filename || !cfg.directHandoff || tab.incognito || [page, url].some(value => domainAllowed(value, cfg.excludedDomains)))
            throw new Error("Este archivo debe descargarse desde el navegador.");
          const active = await browser.downloads.search({ state: "in_progress" });
          if (active.some(item => !item.incognito && [item.url, item.finalUrl].some(value => value && httpURL(value) === url))) {
            reply({ ok: false, browserInProgress: true });
            return;
          }
          const jobs = await addURLs([url], page, "direct-file", filename);
          if (!Array.isArray(jobs) || !jobs.some(job => job && typeof job.id === "string"))
            throw new Error("BrokenDownloader no confirmó la descarga.");
          reply({ ok: true });
          void nativeRequest("open.progress").catch(() => {});
          return;
        }
        if (message.type === "hls-inspect") {
          reply({ ok: true, choices: await nativeRequest("hls.inspect", { url }) });
          return;
        }
        if (message.type === "youtube-inspect") {
          // MessageSender.url can refer to the original document after a playlist navigation.
          if (new URL(url).origin !== site.origin || !youtubeVideo(url)) throw new Error("Selecciona el video de esta pestaña.");
          reply({ ok: true, choices: await inspectYouTubeTab(tabId, url) });
          return;
        }
        const stream = message.stream;
        if (stream !== undefined && stream !== "hls-ts" && stream !== "hls-mp4" && !(typeof stream === "string" && /^youtube:\d{1,4}:\d{1,4}:(mp4|m4a|webm)$/.test(stream))) throw new Error("Formato de streaming inválido.");
        if (typeof stream === "string" && stream.startsWith("youtube:")) {
          if (!youtubeVideo(page) || youtubeVideo(page) !== youtubeVideo(url)) throw new Error("La descarga debe corresponder al video de esta pestaña.");
          await inspectYouTubeTab(tabId, page);
          const latest = await browser.tabs.get(tabId);
          if (youtubeVideo(latest.url || "") !== youtubeVideo(page)) throw new Error("La pestaña cambió de video. Abre de nuevo el selector.");
        }
        const jobs = await addURLs([url], page, stream);
        if (!Array.isArray(jobs) || !jobs.some((job) => job && typeof job.id === "string"))
          throw new Error("BrokenDownloader no confirmó la descarga.");
        reply({ ok: true });
      } catch (error) {
        const detail = error instanceof Error ? error.message : "";
        const oldHost = /operation is not available|invalid add payload/i.test(detail);
        reply({ ok: false, error: oldHost
          ? "Actualiza BrokenDownloader de escritorio para usar los formatos de video."
          : detail || "Comprueba que BrokenDownloader esté abierto y conectado." });
      }
    })();
    return true;
  });
  async function status(error?: unknown) {
    await browser.storage.local.set({
      lastBridgeError:
        error instanceof Error ? error.message : error ? String(error) : "",
      lastChecked: Date.now(),
    });
    await browser.action.setBadgeText({ text: error ? "!" : "" });
    if (error)
      await browser.action.setBadgeBackgroundColor({ color: "#a33c35" });
  }
  async function beat() {
    try {
      await heartbeat();
      await status();
    } catch (e) {
      await status(e);
    }
  }
  async function menus() {
    await browser.contextMenus.removeAll();
    browser.contextMenus.create({
      id: "flux-link",
      title: "Descargar enlace con BrokenDownloader",
      contexts: ["link"],
    });
    browser.contextMenus.create({
      id: "flux-page",
      title: "Enviar dirección de esta página a BrokenDownloader",
      contexts: ["page"],
    });
    browser.contextMenus.create({
      id: "flux-selection",
      title: "Descargar enlaces seleccionados con BrokenDownloader",
      contexts: ["selection"],
    });
  }
  browser.runtime.onInstalled.addListener(() => {
    void browser.scripting.getRegisteredContentScripts().then(scripts => {
      const ids = scripts.filter(script => script.id.startsWith("media-")).map(script => script.id);
      if (ids.length) return browser.scripting.unregisterContentScripts({ ids });
    }).catch(() => {});
    void menus();
    void browser.alarms.create("flux-heartbeat", { periodInMinutes: 1 });
    void beat();
  });
  browser.runtime.onStartup.addListener(() => {
    void menus();
    void browser.alarms.create("flux-heartbeat", { periodInMinutes: 1 });
    void beat();
  });
  browser.alarms.onAlarm.addListener((a) => {
    if (a.name === "flux-heartbeat") {
      void beat();
      void pruneYouTubeCaptures().catch(() => {});
    }
  });
  browser.contextMenus.onClicked.addListener((info, tab) => {
    const urls =
      info.menuItemId === "flux-link"
        ? [info.linkUrl || ""]
        : info.menuItemId === "flux-selection"
          ? info.selectionText?.match(/https?:\/\/[^\s<>"']+/g) || []
          : [info.pageUrl || tab?.url || ""];
    void addURLs(urls, tab?.url)
      .then(() => status())
      .catch((e) => status(e));
  });
});
