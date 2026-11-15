import { browser } from "wxt/browser";
import { hlsManifest, mediaFile, videoResolution } from "../lib/media";

type StreamChoice = { url: string; label: string; stream?: string };
type Panel = { node: HTMLElement; toggle: HTMLButtonElement; menu: HTMLElement; list: HTMLElement; status: HTMLElement; key: string; inspect?: () => Promise<void> };

export default defineContentScript({
  matches: ["http://*/*", "https://*/*"],
  runAt: "document_idle",
  main() {
    if (document.querySelector("broken-downloader-media-root")) return;
    const marker = document.createElement("broken-downloader-media-root");
    marker.hidden = true;
    document.documentElement.append(marker);
    const panels = new Map<HTMLMediaElement, Panel>();
    const encrypted = new WeakSet<HTMLMediaElement>();
    const yt = /(^|\.)youtube\.com$/i.test(location.hostname);
    let scanTimer: ReturnType<typeof setTimeout> | undefined;
    const observed = new Set<string>();
    let observedPage = location.href;
    function observeResources(entries: PerformanceEntry[]) {
      if (observedPage !== location.href) {
        observedPage = location.href;
        observed.clear();
      }
      for (const entry of entries) {
        const url = hlsManifest(entry.name, document.baseURI);
        if (!url) continue;
        observed.delete(url);
        observed.add(url);
        if (observed.size > 4) observed.delete(observed.values().next().value!);
      }
    }

    function candidates(player: HTMLMediaElement, includeObserved: boolean) {
      if (player.mediaKeys || encrypted.has(player)) return [];
      const urls = new Map<string, { url: string; label: string; manifest?: boolean; youtube?: boolean }>();
      if (yt && (location.pathname === "/watch" || location.pathname.startsWith("/shorts/"))) {
        urls.set(location.href, { url: location.href, label: "Ver formatos de YouTube", manifest: true, youtube: true });
      }
      const video = player instanceof HTMLVideoElement;
      const current = player.currentSrc ? new URL(player.currentSrc, document.baseURI) : null;
      if (current) current.hash = "";
      const sources = Array.from(player.querySelectorAll(":scope > source[src]"));
      for (const source of [...sources, player]) {
        const raw = source.getAttribute("src") || (source === player ? player.currentSrc : "");
        const type = source.getAttribute("type") || "";
        const manifest = hlsManifest(raw, document.baseURI, type);
        if (manifest) {
          urls.set(manifest, { url: manifest, label: "Ver calidades HLS", manifest: true });
          continue;
        }
        const file = mediaFile(raw, document.baseURI, type);
        if (!file) continue;
        const active = file.url === current?.href;
        const quality = video
          ? videoResolution(active ? player.videoWidth : undefined, active ? player.videoHeight : undefined, source.getAttribute("data-resolution") || source.getAttribute("data-quality"))
          : source.getAttribute("data-bitrate")?.trim().match(/^\d{2,5}\s*kbps$/i)?.[0];
        const label = [file.format, quality].filter(Boolean).join(" · ");
        if (!urls.has(file.url) || quality) urls.set(file.url, { url: file.url, label });
      }
      if (includeObserved && observedPage === location.href) {
        for (const url of observed)
          if (!urls.has(url)) urls.set(url, { url, label: `Ver calidades HLS · ${urls.size + 1}`, manifest: true });
      }
      return [...urls.values()].slice(0, 40);
    }

    function createPanel(player: HTMLMediaElement) {
      const node = document.createElement("broken-downloader-media-panel");
      if (typeof node.showPopover === "function") node.popover = "manual";
      const shadow = node.attachShadow({ mode: "closed" });
      // Keep player keyboard and pointer shortcuts out of the extension controls.
      for (const type of ["pointerdown", "pointerup", "mousedown", "mouseup", "click", "dblclick", "keydown", "keyup"]) {
        shadow.addEventListener(type, event => event.stopPropagation());
      }
      const css = document.createElement("style");
      css.textContent = `
        :host{display:block;position:fixed;inset:auto;margin:0;padding:0;border:0;background:transparent;overflow:visible;pointer-events:auto;z-index:2147483647;transform:translateX(-100%);width:max-content;max-width:calc(100vw - 16px);font:13px system-ui;color:#f3f4f6}
        :host([hidden]){display:none}
        .menu{border:1px solid #536272;border-radius:7px;background:#20242b;max-width:330px}
        button{cursor:pointer;padding:6px 10px}button.toggle{background:#0066a6;border-radius:6px}
        ul{padding:0;margin:4px;list-style:none;max-height:200px;overflow:auto}
        button{width:100%;text-align:left;border:0;border-radius:4px;background:transparent;color:inherit;font:inherit}
        button:hover,button:focus-visible{background:#354a60}p{margin:5px 8px}p:empty{display:none}
      `;
      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.className = "toggle";
      toggle.textContent = player instanceof HTMLVideoElement ? "↓ Descargar video" : "↓ Descargar audio";
      toggle.setAttribute("aria-expanded", "false");
      const menu = document.createElement("div");
      menu.className = "menu";
      menu.hidden = true;
      const list = document.createElement("ul");
      const status = document.createElement("p");
      status.setAttribute("role", "status");
      menu.append(list, status);
      shadow.append(css, toggle, menu);
      document.documentElement.append(node);
      const panel: Panel = { node, toggle, menu, list, status, key: "" };
      toggle.addEventListener("click", event => {
        if (!event.isTrusted) return;
        menu.hidden = !menu.hidden;
        toggle.setAttribute("aria-expanded", String(!menu.hidden));
        if (!menu.hidden) void panel.inspect?.();
      });
      panels.set(player, panel);
      return panel;
    }

    function scan() {
      const players = [...document.querySelectorAll<HTMLMediaElement>("video, audio")].filter(
        (player) => !(player instanceof HTMLVideoElement) || player.getBoundingClientRect().width >= 140,
      );
      if (yt) {
        const main = players.find(player => player.closest("#movie_player")) ?? players[0];
        players.splice(0, players.length, ...(main ? [main] : []));
      }
      for (const [player, panel] of panels) {
        if (!players.includes(player)) {
          panel.node.remove();
          panels.delete(player);
        }
      }
      for (const player of players) {
        const items = candidates(player, players.length === 1);
        const panel = panels.get(player) || createPanel(player);
        if (!panel.node.isConnected) document.documentElement.append(panel.node);
        const rect = player.getBoundingClientRect();
        panel.node.hidden = !!document.fullscreenElement || rect.bottom < 24 || rect.top >= innerHeight || rect.right < 64 || rect.left >= innerWidth;
        if (panel.node.popover === "manual") {
          const open = panel.node.matches(":popover-open");
          if (!panel.node.hidden && !open) panel.node.showPopover();
          if (panel.node.hidden && open) panel.node.hidePopover();
        }
        panel.node.style.left = `${Math.min(innerWidth - 8, rect.right - 8)}px`;
        panel.node.style.top = `${Math.max(8, rect.top + 8)}px`;
        const key = JSON.stringify(items);
        if (key === panel.key) continue;
        panel.key = key;
        panel.inspect = undefined;
        panel.status.textContent = items.length ? "" : yt
          ? "Esta transmisión de YouTube no expone un archivo o manifiesto compatible."
          : "Todavía no se detectó un archivo directo ni un manifiesto HLS compatible.";
        panel.list.replaceChildren(...items.map(({ url, label, manifest, youtube }) => {
          const row = document.createElement("li");
          const button = document.createElement("button");
          button.textContent = label;
          async function choose() {
            if (button.disabled || !candidates(player, players.length === 1).some((item) => item.url === url)) return;
            button.disabled = true;
            panel.status.textContent = manifest ? "Consultando calidades…" : "Enviando a BrokenDownloader…";
            try {
              if (manifest) {
                const reply = await browser.runtime.sendMessage({ type: youtube ? "youtube-inspect" : "hls-inspect", url });
                if (panel.key !== key || !row.isConnected) return;
                if (!reply?.ok) throw new Error(reply?.error || "No se pudo consultar el manifiesto.");
                const choices = reply.choices as StreamChoice[];
                if (!choices?.length) throw new Error("No se encontraron formatos compatibles para este video.");
                const options = document.createElement("ul");
                for (const choice of choices) {
                  const item = document.createElement("li");
                  const option = document.createElement("button");
                  option.textContent = choice.label;
                  option.addEventListener("click", async (click) => {
                    if (!click.isTrusted || !candidates(player, players.length === 1).some((entry) => entry.url === url)) return;
                    option.disabled = true;
                    panel.status.textContent = "Preparando la descarga…";
                    try {
                      const selected = choice.stream ? choice : (await inspectVariant(choice.url));
                      await queue(selected);
                    } catch (error) {
                      panel.status.textContent = error instanceof Error ? error.message : "No se pudo enviar la variante.";
                    } finally {
                      option.disabled = false;
                    }
                  });
                  item.append(option);
                  options.append(item);
                }
                row.querySelector("ul")?.remove();
                row.append(options);
                panel.status.textContent = "Selecciona una calidad para descargar.";
              } else await queue({ url, label });
            } catch (error) {
              if (panel.key === key && row.isConnected)
                panel.status.textContent = error instanceof Error ? error.message : "Comprueba la conexión con BrokenDownloader.";
            } finally {
              button.disabled = false;
            }
          }
          button.addEventListener("click", event => { if (event.isTrusted) void choose(); });
          if (youtube) panel.inspect = choose;
          async function queue(choice: StreamChoice) {
            const reply = await browser.runtime.sendMessage({ type: "media-download", url: choice.url, stream: choice.stream });
            if (!reply?.ok) throw new Error(reply?.error || "No se pudo enviar la descarga.");
            if (panel.key !== key) return;
            panel.menu.hidden = true;
            panel.toggle.setAttribute("aria-expanded", "false");
            panel.status.textContent = "Descarga añadida a BrokenDownloader.";
          }
          row.append(button);
          return row;
        }));
        queueMicrotask(() => {
          if (panel.key === key && !panel.menu.hidden) void panel.inspect?.();
        });
      }
    }
    async function inspectVariant(url: string): Promise<StreamChoice> {
      const reply = await browser.runtime.sendMessage({ type: "hls-inspect", url });
      const choice = reply?.choices?.[0] as StreamChoice | undefined;
      if (!reply?.ok || !choice?.stream) throw new Error(reply?.error || "La variante HLS no es compatible.");
      return choice;
    }
    function schedule() {
      if (scanTimer) return;
      scanTimer = setTimeout(() => { scanTimer = undefined; scan(); }, 150);
    }
    document.addEventListener("encrypted", (event) => {
      if (event.target instanceof HTMLMediaElement) {
        encrypted.add(event.target);
        schedule();
      }
    }, true);
    for (const event of ["loadedmetadata", "emptied", "loadstart"]) document.addEventListener(event, schedule, true);
    window.addEventListener("resize", schedule);
    document.addEventListener("yt-navigate-finish", schedule);
    window.addEventListener("scroll", schedule, true);
    document.addEventListener("fullscreenchange", schedule);
    new MutationObserver(schedule).observe(document.documentElement, {
      subtree: true, childList: true, attributes: true,
      attributeFilter: ["src", "type", "data-resolution", "data-quality", "data-bitrate", "class", "hidden"],
    });
    if (PerformanceObserver.supportedEntryTypes.includes("resource")) {
      const resources = new PerformanceObserver((list) => {
        observeResources(list.getEntries());
        schedule();
      });
      resources.observe({ type: "resource", buffered: true });
    }
    scan();
  },
});
