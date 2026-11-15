import { useEffect, useState } from "react";
import { bytes, command, type BrowserDownloadGroup } from "../bridge";

const labels: Record<string, string> = {
  active: "Descargando", paused: "Pausada", complete: "Completada",
  interrupted: "Interrumpida", review: "Revisar en el navegador",
};

export function BrowserTransfers({ groups, busy, onAction }: {
  groups: BrowserDownloadGroup[];
  busy: boolean;
  onAction: (browser: string, profile: string, id: number, action: string) => void;
}) {
  if (!groups.some(group => group.items.length)) return null;
  return <section className="panel">
    <div className="panel-header"><div>
      <h2>Descargas del navegador</h2>
      <p>El navegador transfiere el archivo y BrokenDownloader controla el progreso.</p>
    </div></div>
    <div style={{ maxHeight: 300, overflowY: "auto" }}>
      {groups.flatMap(group => group.items.map(item => <div className="folder-row" key={`${group.profile}:${item.id}:${item.startedAt ?? ""}`}>
        <div>
          <strong>{item.filename}</strong>
          <span>{group.browser} · {labels[item.status]} · {bytes(item.completed)}{item.total >= 0 ? ` de ${bytes(item.total)}` : ""}</span>
        </div>
        {item.status === "active" && <button disabled={busy} onClick={() => onAction(group.browser, group.profile, item.id, "pause")}>Pausar</button>}
        {item.status === "paused" && <button disabled={busy} onClick={() => onAction(group.browser, group.profile, item.id, "resume")}>Continuar</button>}
        {["active", "paused"].includes(item.status) && <button disabled={busy} onClick={() => {
          if (window.confirm(`¿Cancelar la descarga de ${item.filename}?`)) onAction(group.browser, group.profile, item.id, "cancel");
        }}>Cancelar</button>}
      </div>))}
    </div>
  </section>;
}

export function BrowserDownloadHistory() {
  const [groups, setGroups] = useState<BrowserDownloadGroup[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    void command<BrowserDownloadGroup[]>("browser.downloads.history").then(result => {
      if (active) setGroups(result);
    }).catch(err => { if (active) setError(String(err)); });
    return () => { active = false; };
  }, []);
  if (error) return <p role="alert">No se pudo abrir el historial del navegador. {error}</p>;
  return <BrowserTransfers groups={groups} busy={false} onAction={() => {}} />;
}
