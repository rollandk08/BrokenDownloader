import { browser } from "wxt/browser";
import { domainAllowed, settings, type Settings } from "../lib/bridge";
import { directFileName, guardedDownload } from "../lib/direct-file";

export default defineContentScript({
  matches: ["http://*/*", "https://*/*"],
  runAt: "document_start",
  main() {
    let cfg: Settings | undefined;
    const browserNext = new WeakSet<HTMLAnchorElement>();
    const inFlight = new WeakSet<HTMLAnchorElement>();
    const refresh = () => { void settings().then(value => { cfg = value; }).catch(() => {}); };
    refresh();
    browser.storage.onChanged.addListener((changes, area) => { if (area === "local" && changes.settings) refresh(); });

    window.addEventListener("click", event => {
      if (!cfg?.directHandoff || !event.isTrusted || !event.cancelable || event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
      const link = event.composedPath().find(node => node instanceof HTMLAnchorElement) as HTMLAnchorElement | undefined;
      if (!link || link.hasAttribute("onclick") || !["", "_self", "_blank"].includes(link.target)) return;
      if (browserNext.delete(link)) return;
      if ([location.href, link.href].some(url => domainAllowed(url, cfg!.excludedDomains))) return;
      if (guardedDownload(`${link.innerText} ${link.title} ${link.getAttribute("aria-label") || ""}`)) return;
      if (domainAllowed(location.href, ["mediafire.com"]) && guardedDownload(document.body?.innerText || "")) return;
      const filename = directFileName(link.href, link.getAttribute("download") || "");
      if (!filename) return;
      if (inFlight.has(link)) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return;
      }
      if (!window.confirm(`¿Descargar ${filename} con BrokenDownloader?\n\nAceptar: usar BrokenDownloader.\nCancelar: dejar el clic al navegador.`)) return;
      event.preventDefault();
      // Cancel navigation and site handlers that could launch a second request.
      event.stopImmediatePropagation();
      inFlight.add(link);
      void browser.runtime.sendMessage({ type: "direct-file", url: link.href, filename }).then(reply => {
        if (reply?.browserInProgress) {
          window.alert("El navegador ya está descargando este archivo. BrokenDownloader no inició otra transferencia.");
          return;
        }
        if (!reply?.ok) throw new Error(reply?.error || "El puente no confirmó la tarea.");
      }).catch(error => {
        browserNext.add(link);
        window.alert(`${error instanceof Error ? error.message : String(error)}\n\nRevisa la lista de BrokenDownloader. Si la tarea no aparece, vuelve a pulsar el enlace para usar el navegador.`);
      }).finally(() => inFlight.delete(link));
    }, { capture: true });
  },
});
