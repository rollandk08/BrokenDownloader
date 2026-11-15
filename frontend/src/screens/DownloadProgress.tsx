import { useEffect, useState } from "react";
import { activeStates, blankSnapshot, bytes, onSnapshot, openActiveDownloads, snapshot } from "../bridge";

const labels: Record<string, string> = {
  active: "Descargando", paused: "En pausa", complete: "Completada",
  interrupted: "Interrumpida", review: "Revisar en el navegador",
  queued: "En cola", probing: "Consultando el servidor", downloading: "Descargando",
  retrying: "Reintentando", assembling: "Ensamblando", verifying: "Verificando",
  failed: "Fallida", cancelled: "Cancelada",
};

export function DownloadProgress() {
  const [data, setData] = useState(blankSnapshot);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    const unsubscribe = onSnapshot(setData);
    void snapshot().then(state => { if (live) setData(state); }).catch(() => {});
    return () => { live = false; unsubscribe(); };
  }, []);
  const items = data.downloads.filter(item => item.stream === "direct-file").map(item => ({
    ...item, key: `direct:${item.id}`, startedAt: item.createdAt,
    status: item.status === "completed" ? "complete" : item.status,
  }));
  const current = items.filter(item => item.status === "paused" || activeStates.includes(item.status));
  const display = current.length ? current : items.sort((a, b) => (b.startedAt || "").localeCompare(a.startedAt || "")).slice(0, 1);
  return <main className="compact-progress">
    <button type="button" className="compact-progress-open" onClick={() => {
      setError("");
      void openActiveDownloads().catch(() => setError("No se pudo abrir la lista de descargas."));
    }}>Ver en curso</button>
    {error && <p role="alert">{error}</p>}
    {display.map(item => {
      const percent = item.status === "complete" ? 100 : item.total > 0 ? Math.min(99, Math.floor(100 * item.completed / item.total)) : undefined;
      return <article key={item.key}>
        <div className="compact-progress-heading"><strong title={item.filename}>{item.filename}</strong><b>{percent === undefined ? "—" : `${percent}%`}</b></div>
        <progress aria-label={item.filename} max={100} value={percent} />
        <small>{labels[item.status]} · {bytes(item.completed)}{item.total >= 0 ? ` de ${bytes(item.total)}` : ""}</small>
        {item.error && <p role="alert">{item.error}</p>}
      </article>;
    })}
    {!display.length && <p>Esperando el progreso…</p>}
  </main>;
}
