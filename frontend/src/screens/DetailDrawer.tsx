import {
  Clock3,
  Copy,
  FolderOpen,
  Pause,
  Play,
  ShieldCheck,
  X,
  Zap,
} from "lucide-react";
import {
  activeStates,
  bytes,
  elapsed,
  type Download as DownloadJob,
} from "../bridge";
import { Button, FileBadge, Status, percent } from "../components/Visuals";

export function DetailDrawer({
  download: d,
  onClose,
  onAction,
  onOpen,
  onCopy,
}: {
  download: DownloadJob;
  onClose: () => void;
  onAction: (id: string, action: string) => void;
  onOpen: (id: string) => void;
  onCopy: (text: string) => Promise<void>;
}) {
  return (
    <div
      className="drawer-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <aside
        className="detail-drawer"
        role="dialog"
        aria-modal="true"
        aria-label="Detalle de descarga"
      >
        <header>
          <h2>Detalles de descarga</h2>
          <button
            className="icon-button"
            onClick={onClose}
            aria-label="Cerrar detalle"
          >
            <X size={18} />
          </button>
        </header>
        <div className="detail-body">
          <FileBadge name={d.filename} />
          <h3>{d.filename}</h3>
          <Status state={d.status} />
          <div className="detail-progress">
            <strong>
              {percent(d).toFixed(1)}
              <small>%</small>
            </strong>
            <div className={`progress-track ${d.status}`}>
              <span style={{ width: `${percent(d)}%` }} />
            </div>
            <p>
              {bytes(d.completed)} de{" "}
              {d.total > 0 ? bytes(d.total) : "tamaño desconocido"}
            </p>
          </div>
          <div className="detail-metrics">
            <div>
              <Zap size={15} />
              <span>Velocidad</span>
              <strong>{bytes(d.speed || 0)}/s</strong>
            </div>
            <div>
              <Clock3 size={15} />
              <span>Restante</span>
              <strong>{d.speed > 0 ? elapsed(d.eta) : "—"}</strong>
            </div>
          </div>
          {d.error && (
            <div className="form-error">
              <strong>No se pudo continuar</strong>
              <p>{d.error}</p>
            </div>
          )}
          <dl className="detail-list">
            <dt>Enlace original</dt>
            <dd className="url-detail">
              {d.url}
              <button
                className="icon-button"
                onClick={() => void onCopy(d.url)}
                title="Copiar enlace"
              >
                <Copy size={14} />
              </button>
            </dd>
            <dt>Carpeta de destino</dt>
            <dd>{d.directory}</dd>
            <dt>Añadida</dt>
            <dd>
              {d.createdAt
                ? new Date(d.createdAt).toLocaleString("es-PE")
                : "—"}
            </dd>
            <dt>Última actualización</dt>
            <dd>
              {d.updatedAt
                ? new Date(d.updatedAt).toLocaleString("es-PE")
                : "—"}
            </dd>
            <dt>Identificador</dt>
            <dd className="mono">{d.id}</dd>
            {d.expectedSHA256 && (
              <>
                <dt>SHA-256 esperado</dt>
                <dd className="mono hash">{d.expectedSHA256}</dd>
              </>
            )}
          </dl>
          <div className="detail-callout">
            <ShieldCheck size={17} />
            <p>
              El progreso se conserva en tu espacio local para continuar cuando
              el servidor lo permita.
            </p>
          </div>
        </div>
        <footer>
          {activeStates.includes(d.status) ? (
            <Button icon={Pause} onClick={() => onAction(d.id, "pause")}>
              Pausar
            </Button>
          ) : (
            d.status !== "completed" && (
              <Button
                icon={Play}
                variant="primary"
                onClick={() =>
                  onAction(d.id, d.status === "failed" ? "retry" : "resume")
                }
              >
                Continuar
              </Button>
            )
          )}
          <Button icon={FolderOpen} onClick={() => onOpen(d.id)}>
            Abrir carpeta
          </Button>
        </footer>
      </aside>
    </div>
  );
}
