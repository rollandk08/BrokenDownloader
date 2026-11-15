import { useEffect, useState, type FormEvent } from "react";
import {
  ArrowDownToLine,
  CalendarClock,
  Check,
  CheckCircle2,
  ChevronDown,
  Folder,
  Gauge,
  Globe2,
  HardDrive,
  Info,
  Link2,
  LoaderCircle,
  Settings2,
  ShieldCheck,
} from "lucide-react";
import {
  bytes,
  chooseDirectory,
  chooseExecutable,
  command,
  stateLabels,
  type Browser,
  type Download as DownloadJob,
  type Queue,
  type Schedule,
  type Settings,
} from "../bridge";
import { Button, Field, FileBadge } from "../components/Visuals";

export function AddForm({
  settings,
  busy,
  onClose,
  onSubmit,
}: {
  settings: Settings;
  busy: boolean;
  onClose: () => void;
  onSubmit: (value: unknown) => Promise<void>;
}) {
  const [urls, setUrls] = useState(() => {
    const dropped = sessionStorage.getItem("flux-dropped-urls") || "";
    sessionStorage.removeItem("flux-dropped-urls");
    return dropped;
  });
  const [directory, setDirectory] = useState(settings.downloadDirectory || "");
  const [filename, setFilename] = useState("");
  const [hash, setHash] = useState("");
  const [paused, setPaused] = useState(false);
  const [error, setError] = useState("");
  const lines = urls
    .split(/[\r\n]+/)
    .map((s) => s.trim())
    .filter((s) => s && !s.startsWith("#"));
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!lines.length) {
      setError("Añade al menos un enlace.");
      return;
    }
    if (
      lines.some((u) => {
        try {
          return !["http:", "https:"].includes(new URL(u).protocol);
        } catch {
          return true;
        }
      })
    ) {
      setError("Usa enlaces completos que comiencen con http:// o https://.");
      return;
    }
    if (hash && !/^[a-f0-9]{64}$/i.test(hash)) {
      setError("El SHA-256 debe contener 64 caracteres hexadecimales.");
      return;
    }
    try {
      await onSubmit({
        urls: lines,
        directory: directory === (settings.downloadDirectory || "") ? "" : directory,
        filename: lines.length === 1 ? filename : "",
        expectedSHA256: lines.length === 1 ? hash : "",
        startPaused: paused,
      });
    } catch (e) {
      setError(String(e));
    }
  }
  return (
    <form onSubmit={submit}>
      <div className="modal-body">
        <Field
          label="Enlace de descarga"
          hint="Puedes pegar varios enlaces, uno por línea."
        >
          <textarea
            rows={4}
            autoFocus
            value={urls}
            onChange={(e) => setUrls(e.target.value)}
            placeholder="https://ejemplo.com/archivo.zip"
            required
          />
        </Field>
        <Field label="Guardar en" hint="La carpeta predeterminada organiza los archivos por tipo.">
          <div className="input-with-button">
            <Folder size={16} />
            <input
              value={directory}
              onChange={(e) => setDirectory(e.target.value)}
              placeholder="Carpeta predeterminada"
            />
            <button
              type="button"
              onClick={async () => {
                try {
                  const p = await chooseDirectory();
                  if (p) setDirectory(p);
                } catch (e) {
                  setError(String(e));
                }
              }}
            >
              Explorar…
            </button>
          </div>
        </Field>
        {lines.length <= 1 && (
          <>
            <Field
              label="Nombre del archivo"
              hint="Déjalo vacío para usar el nombre del servidor."
            >
              <input
                value={filename}
                onChange={(e) => setFilename(e.target.value)}
                placeholder="Nombre automático"
              />
            </Field>
            <details className="advanced-fields">
              <summary>
                <ShieldCheck size={14} />
                Comprobación de integridad
                <ChevronDown size={13} />
              </summary>
              <Field label="SHA-256 esperado (opcional)">
                <input
                  value={hash}
                  onChange={(e) => setHash(e.target.value.trim())}
                  className="mono"
                  placeholder="64 caracteres hexadecimales"
                  maxLength={64}
                />
              </Field>
            </details>
          </>
        )}
        <label className="check-label">
          <input
            type="checkbox"
            checked={paused}
            onChange={(e) => setPaused(e.target.checked)}
          />
          Añadir en pausa y descargar más tarde
        </label>
        {error && (
          <div className="form-error" role="alert">
            {error}
          </div>
        )}
      </div>
      <div className="modal-footer">
        <span className="muted">
          {lines.length > 1
            ? `${lines.length} enlaces detectados`
            : "HTTP y HTTPS"}
        </span>
        <Button onClick={onClose}>Cancelar</Button>
        <Button
          type="submit"
          icon={busy ? LoaderCircle : ArrowDownToLine}
          variant="primary"
          disabled={busy}
        >
          {paused ? "Añadir descarga" : "Empezar descarga"}
        </Button>
      </div>
    </form>
  );
}

export function QueueForm({
  queue,
  downloads,
  busy,
  onClose,
  onSubmit,
}: {
  queue: Queue | null;
  downloads: DownloadJob[];
  busy: boolean;
  onClose: () => void;
  onSubmit: (v: unknown) => Promise<void>;
}) {
  const [name, setName] = useState(queue?.name || "");
  const [concurrency, setConcurrency] = useState(queue?.concurrency || 2);
  const [ids, setIds] = useState(queue?.downloadIds || []);
  const [error, setError] = useState("");
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        try {
          await onSubmit({
            id: queue?.id,
            name,
            concurrency,
            downloadIds: ids,
          });
        } catch (e) {
          setError(String(e));
        }
      }}
    >
      <div className="modal-body">
        <div className="form-grid">
          <Field label="Nombre de la cola">
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Por ejemplo: Trabajo"
              required
              maxLength={100}
            />
          </Field>
          <Field label="Descargas simultáneas">
            <input
              type="number"
              value={concurrency}
              min={1}
              onChange={(e) => setConcurrency(Number(e.target.value))}
              required
            />
          </Field>
        </div>
        <div className="field">
          <span>
            Archivos de esta cola <small>({ids.length})</small>
          </span>
          <div className="pick-list">
            {downloads.map((d) => (
              <label key={d.id}>
                <input
                  type="checkbox"
                  checked={ids.includes(d.id)}
                  onChange={() =>
                    setIds((p) =>
                      p.includes(d.id)
                        ? p.filter((x) => x !== d.id)
                        : [...p, d.id],
                    )
                  }
                />
                <FileBadge name={d.filename} />
                <span>
                  <strong>{d.filename}</strong>
                  <small>
                    {bytes(d.total)} · {stateLabels[d.status] || d.status}
                  </small>
                </span>
              </label>
            ))}
            {!downloads.length && (
              <p>
                Añade descargas primero. Podrás incorporarlas a esta cola
                después.
              </p>
            )}
          </div>
        </div>
        {error && <div className="form-error">{error}</div>}
      </div>
      <div className="modal-footer">
        <Button onClick={onClose}>Cancelar</Button>
        <Button variant="primary" type="submit" icon={Check} disabled={busy}>
          Guardar cola
        </Button>
      </div>
    </form>
  );
}

export function ScheduleForm({
  schedule,
  queues,
  busy,
  onClose,
  onSubmit,
}: {
  schedule: Schedule | null;
  queues: Queue[];
  busy: boolean;
  onClose: () => void;
  onSubmit: (v: unknown) => Promise<void>;
}) {
  const [name, setName] = useState(schedule?.name || "");
  const [queueId, setQueueId] = useState(
    schedule?.queueId || queues[0]?.id || "",
  );
  const [kind, setKind] = useState<"once" | "daily">(schedule?.kind || "once");
  const [startAt, setStartAt] = useState(schedule?.startAt || "");
  const [endAt, setEndAt] = useState(schedule?.endAt || "");
  const [timezone, setTimezone] = useState(
    schedule?.timezone ||
      Intl.DateTimeFormat().resolvedOptions().timeZone ||
      "America/Lima",
  );
  const [enabled, setEnabled] = useState(schedule?.enabled ?? true);
  const [error, setError] = useState("");
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        try {
          await onSubmit({
            ...schedule,
            name,
            queueId,
            kind,
            startAt,
            endAt,
            timezone,
            enabled,
            days: schedule?.days || "",
          });
        } catch (e) {
          setError(String(e));
        }
      }}
    >
      <div className="modal-body">
        <Field label="Nombre">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Por ejemplo: Descargas de la noche"
            required
          />
        </Field>
        <Field label="Cola">
          <select
            value={queueId}
            onChange={(e) => setQueueId(e.target.value)}
            required
          >
            {queues.map((q) => (
              <option value={q.id} key={q.id}>
                {q.name}
              </option>
            ))}
          </select>
        </Field>
        <div className="segmented-control">
          <button
            type="button"
            className={kind === "once" ? "selected" : ""}
            onClick={() => {
              setKind("once");
              setStartAt("");
              setEndAt("");
            }}
          >
            Una vez
          </button>
          <button
            type="button"
            className={kind === "daily" ? "selected" : ""}
            onClick={() => {
              setKind("daily");
              setStartAt("");
              setEndAt("");
            }}
          >
            Todos los días
          </button>
        </div>
        <div className="form-grid">
          <Field
            label={
              kind === "once" ? "Fecha y hora de inicio" : "Hora de inicio"
            }
          >
            <input
              type={kind === "once" ? "datetime-local" : "time"}
              value={startAt}
              onChange={(e) => setStartAt(e.target.value)}
              required
            />
          </Field>
          <Field label="Detener a las (opcional)">
            <input
              type={kind === "once" ? "datetime-local" : "time"}
              value={endAt}
              onChange={(e) => setEndAt(e.target.value)}
            />
          </Field>
        </div>
        <Field label="Zona horaria">
          <input
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
            placeholder="America/Lima"
            required
          />
        </Field>
        <label className="check-label">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
          />
          Activar programación
        </label>
        {error && <div className="form-error">{error}</div>}
      </div>
      <div className="modal-footer">
        <Button onClick={onClose}>Cancelar</Button>
        <Button
          type="submit"
          variant="primary"
          icon={CalendarClock}
          disabled={busy}
        >
          Guardar horario
        </Button>
      </div>
    </form>
  );
}

export function BrowserForm({
  browser,
  busy,
  onClose,
  onSubmit,
}: {
  browser: Browser;
  busy: boolean;
  onClose: () => void;
  onSubmit: (op: string, p: unknown) => Promise<void>;
}) {
  const [executable, setExecutable] = useState(browser.executable || "");
  const [extensionId, setExtensionId] = useState(browser.extensionId || "");
  const [error, setError] = useState("");
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        try {
          if (executable && executable !== browser.executable)
            await command("browsers.manual", {
              browserId: browser.id,
              executable,
            });
          await onSubmit("browsers.register", {
            browserId: browser.id,
            extensionId,
          });
        } catch (e) {
          setError(String(e));
        }
      }}
    >
      <div className="modal-body">
        <div className="form-callout">
          <Globe2 size={21} />
          <p>
            Activa la extensión de BrokenDownloader en la página de extensiones de{" "}
            {browser.name}. Después copia su identificador aquí para registrar
            la conexión.
          </p>
        </div>
        <Field
          label="Ejecutable del navegador"
          hint="Usa una ruta manual si la detección automática no lo encuentra."
        >
          <div className="input-with-button">
            <input
              value={executable}
              onChange={(e) => setExecutable(e.target.value)}
              placeholder="C:\…\navegador.exe"
            />
            <button
              type="button"
              onClick={async () => {
                try {
                  const p = await chooseExecutable();
                  if (p) setExecutable(p);
                } catch (e) {
                  setError(String(e));
                }
              }}
            >
              Explorar…
            </button>
          </div>
        </Field>
        <Field
          label={
            browser.family === "firefox"
              ? "ID de la extensión de Firefox"
              : "ID de la extensión de Chromium"
          }
          hint={
            browser.family === "firefox"
              ? "Identificador declarado por la extensión."
              : "32 letras, visibles en la página de extensiones con el modo desarrollador activo."
          }
        >
          <input
            value={extensionId}
            onChange={(e) => setExtensionId(e.target.value.trim())}
            placeholder={
              browser.family === "firefox"
                ? "extension@brokendownloader.local"
                : "abcdefghijklmnopabcdefghijklmnop"
            }
            required
          />
        </Field>
        {browser.hostRegistered && (
          <div className="note-panel compact">
            <Info size={15} />
            <p>
              El host está registrado. Una comunicación de la extensión
              confirmará la conexión.
            </p>
          </div>
        )}
        {error && <div className="form-error">{error}</div>}
      </div>
      <div className="modal-footer">
        <Button onClick={onClose}>Cancelar</Button>
        <Button type="submit" variant="primary" icon={Link2} disabled={busy}>
          Registrar conexión
        </Button>
      </div>
    </form>
  );
}

export function SettingsScreen({
  settings,
  busy,
  connectionOnly,
  onSave,
  onBackup,
  onDirectory,
}: {
  settings: Settings;
  busy: boolean;
  connectionOnly: boolean;
  onSave: (s: Settings) => Promise<void>;
  onBackup: () => void;
  onDirectory: () => Promise<string>;
}) {
  const [form, setForm] = useState<Settings>(settings);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  useEffect(() => {
    setForm(settings);
  }, [settings]);
  const set = (key: string, value: unknown) => {
    setForm((p) => ({ ...p, [key]: value }));
    setSaved(false);
  };
  return (
    <form
      className="settings-layout"
      onSubmit={async (e) => {
        e.preventDefault();
        setError("");
        try {
          await onSave(form);
          setSaved(true);
        } catch (e) {
          setError(String(e));
        }
      }}
    >
      <section className="panel settings-panel">
        <div className="panel-header">
          <div>
            <h2>
              {connectionOnly ? "Transferencia y conexiones" : "Descargas"}
            </h2>
            <p>
              {connectionOnly
                ? "Ajusta la concurrencia y la recuperación de transferencias."
                : "Elige dónde se guardan tus nuevos archivos."}
            </p>
          </div>
          {connectionOnly ? <Gauge size={19} /> : <Folder size={19} />}
        </div>
        {!connectionOnly && (
          <div className="settings-section">
            <Field label="Carpeta predeterminada">
              <div className="input-with-button">
                <Folder size={16} />
                <input
                  value={form.downloadDirectory || ""}
                  onChange={(e) => set("downloadDirectory", e.target.value)}
                  required
                />
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const p = await onDirectory();
                      if (p) set("downloadDirectory", p);
                    } catch (e) {
                      setError(String(e));
                    }
                  }}
                >
                  Explorar…
                </button>
              </div>
            </Field>
          </div>
        )}
        <div className="settings-section">
          <div className="form-grid">
            <Field
              label="Descargas simultáneas"
              hint="Archivos que pueden transferirse al mismo tiempo."
            >
              <input
                type="number"
                value={form.concurrentDownloads ?? 3}
                onChange={(e) =>
                  set("concurrentDownloads", Number(e.target.value))
                }
                min={1}
                required
              />
            </Field>
            <Field
              label="Conexiones por archivo"
              hint="La división en segmentos depende del soporte del servidor."
            >
              <input
                type="number"
                value={form.connectionsPerDownload ?? 8}
                onChange={(e) =>
                  set("connectionsPerDownload", Number(e.target.value))
                }
                min={1}
                required
              />
            </Field>
            <Field
              label="Límite de velocidad (KB/s)"
              hint="0 para descargar sin un límite configurado."
            >
              <input
                type="number"
                value={(form.speedLimit || 0) / 1024}
                onChange={(e) =>
                  set("speedLimit", Math.round(Number(e.target.value) * 1024))
                }
                min={0}
                step={1}
                required
              />
            </Field>
            <Field
              label="Intentos de recuperación"
              hint="Número máximo de reintentos tras un fallo."
            >
              <input
                type="number"
                value={form.retries ?? 3}
                onChange={(e) => set("retries", Number(e.target.value))}
                min={0}
                required
              />
            </Field>
            <Field label="Tiempo de espera (segundos)">
              <input
                type="number"
                value={form.timeoutSeconds ?? 30}
                onChange={(e) => set("timeoutSeconds", Number(e.target.value))}
                min={5}
                max={600}
                required
              />
            </Field>
          </div>
        </div>
      </section>
      {!connectionOnly && (
        <>
          <section className="panel settings-panel">
            <div className="panel-header">
              <div>
                <h2>Aplicación y apariencia</h2>
                <p>BrokenDownloader, a tu manera.</p>
              </div>
              <Settings2 size={19} />
            </div>
            <div className="setting-row">
              <div>
                <strong>Tema de la aplicación</strong>
                <p>Colores oscuros o un espacio más luminoso.</p>
              </div>
              <select
                value={form.theme || "dark"}
                onChange={(e) => set("theme", e.target.value)}
              >
                <option value="dark">Oscuro</option>
                <option value="light">Claro</option>
              </select>
            </div>
            <div className="setting-row">
              <div>
                <strong>Seguir en la bandeja del sistema</strong>
                <p>
                  Al cerrar la ventana, mantén BrokenDownloader disponible junto al reloj.
                </p>
              </div>
              <label className="toggle">
                <input
                  aria-label="Minimizar a bandeja al cerrar"
                  type="checkbox"
                  checked={!!form.minimizeToTray}
                  onChange={(e) => set("minimizeToTray", e.target.checked)}
                />
                <span />
              </label>
            </div>
            <div className="setting-row">
              <div>
                <strong>Iniciar con Windows</strong>
                <p>Abre BrokenDownloader al iniciar sesión en tu equipo.</p>
              </div>
              <label className="toggle">
                <input
                  aria-label="Iniciar con Windows"
                  type="checkbox"
                  checked={!!form.startWithWindows}
                  onChange={(e) => set("startWithWindows", e.target.checked)}
                />
                <span />
              </label>
            </div>
          </section>
          <section className="panel settings-panel">
            <div className="panel-header">
              <div>
                <h2>Tu espacio local</h2>
                <p>Conserva una copia del estado de tus descargas.</p>
              </div>
              <HardDrive size={19} />
            </div>
            <div className="setting-row">
              <div>
                <strong>Copia de seguridad</strong>
                <p>Guarda una copia de la base de datos de BrokenDownloader.</p>
              </div>
              <Button icon={HardDrive} onClick={onBackup} disabled={busy}>
                Crear copia
              </Button>
            </div>
          </section>
        </>
      )}
      {error && <div className="form-error">{error}</div>}
      <div className="settings-save">
        <span>
          {saved ? (
            <>
              <CheckCircle2 size={15} />
              Preferencias guardadas
            </>
          ) : (
            <>Los ajustes se guardan en este equipo.</>
          )}
        </span>
        <Button
          type="submit"
          icon={busy ? LoaderCircle : Check}
          variant="primary"
          disabled={busy}
        >
          Guardar cambios
        </Button>
      </div>
    </form>
  );
}
