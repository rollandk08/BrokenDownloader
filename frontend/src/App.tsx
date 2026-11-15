import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { BrowserDownloadHistory, BrowserTransfers } from "./screens/BrowserTransfers";
import {
  Activity,
  ArrowDown,
  ArrowDownToLine,
  ArrowUpDown,
  Bell,
  CalendarClock,
  Check,
  CheckCheck,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  CircleHelp,
  Clock3,
  Copy,
  Download,
  ExternalLink,
  File,
  Folder,
  FolderOpen,
  Gauge,
  Globe2,
  HardDrive,
  History,
  Info,
  LayoutDashboard,
  Link2,
  ListOrdered,
  LoaderCircle,
  Moon,
  MoreHorizontal,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Search,
  Settings2,
  ShieldCheck,
  Sun,
  Trash2,
  X,
  XCircle,
  Zap,
  type LucideIcon,
} from "lucide-react";
import {
  activeDownloadsRequest,
  activeStates,
  blankSnapshot,
  bytes,
  chooseDirectory,
  command,
  elapsed,
  onEngineError,
  onOpenActiveDownloads,
  onSnapshot,
  openExtensionPage,
  snapshot,
  type Browser,
  type Download as DownloadJob,
  type Queue,
  type Schedule,
  type Snapshot,
} from "./bridge";
import {
  Button,
  Empty,
  FileBadge,
  Metric,
  Modal,
  percent,
  Sparkline,
  Status,
  type Sample,
} from "./components/Visuals";
import {
  AddForm,
  BrowserForm,
  QueueForm,
  ScheduleForm,
  SettingsScreen,
} from "./screens/Forms";
import { DetailDrawer } from "./screens/DetailDrawer";

type Screen =
  | "dashboard"
  | "active"
  | "completed"
  | "paused"
  | "failed"
  | "history"
  | "queues"
  | "schedules"
  | "settings"
  | "connections"
  | "folders"
  | "browsers"
  | "stats"
  | "about";
type Dialog = "add" | "queue" | "schedule" | "browser" | "delete" | null;
const labels: Record<Screen, string> = {
  dashboard: "Vista general",
  active: "En curso",
  completed: "Completadas",
  paused: "Pausadas",
  failed: "Con errores",
  history: "Historial",
  queues: "Colas de descarga",
  schedules: "Programación",
  settings: "Preferencias",
  connections: "Conexiones",
  folders: "Carpetas",
  browsers: "Navegadores",
  stats: "Estadísticas",
  about: "Acerca de BrokenDownloader",
};
const nav: {
  title: string;
  items: { id: Screen; label: string; icon: LucideIcon }[];
}[] = [
  {
    title: "ESPACIO DE TRABAJO",
    items: [
      { id: "dashboard", label: "Vista general", icon: LayoutDashboard },
      { id: "active", label: "En curso", icon: ArrowDownToLine },
      { id: "completed", label: "Completadas", icon: CheckCircle2 },
      { id: "paused", label: "Pausadas", icon: Pause },
      { id: "failed", label: "Con errores", icon: XCircle },
      { id: "history", label: "Historial", icon: History },
    ],
  },
  {
    title: "ORGANIZACIÓN",
    items: [
      { id: "queues", label: "Colas de descarga", icon: ListOrdered },
      { id: "schedules", label: "Programación", icon: CalendarClock },
      { id: "folders", label: "Carpetas", icon: Folder },
      { id: "stats", label: "Estadísticas", icon: Activity },
    ],
  },
  {
    title: "APLICACIÓN",
    items: [
      { id: "browsers", label: "Navegadores", icon: Globe2 },
      { id: "connections", label: "Conexiones", icon: Gauge },
      { id: "settings", label: "Preferencias", icon: Settings2 },
    ],
  },
];
const safeHost = (url: string) => {
  try {
    return new URL(url).hostname;
  } catch {
    return url;
  }
};

export default function App() {
  const [data, setData] = useState<Snapshot>(blankSnapshot);
  const [screen, setScreen] = useState<Screen>("dashboard");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [toast, setToast] = useState("");
  const [dialog, setDialog] = useState<Dialog>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState("newest");
  const [filter, setFilter] = useState("all");
  const [detail, setDetail] = useState<DownloadJob | null>(null);
  const [queueEdit, setQueueEdit] = useState<Queue | null>(null);
  const [scheduleEdit, setScheduleEdit] = useState<Schedule | null>(null);
  const [browserEdit, setBrowserEdit] = useState<Browser | null>(null);
  const [context, setContext] = useState<{
    x: number;
    y: number;
    download: DownloadJob;
  } | null>(null);
  const [samples, setSamples] = useState<Sample[]>([]);
  const [theme, setTheme] = useState(
    localStorage.getItem("flux-theme") || "dark",
  );
  const [notify, setNotify] = useState(
    localStorage.getItem("flux-notify") !== "false",
  );
  const searchRef = useRef<HTMLInputElement>(null);
  const previous = useRef<Map<string, string>>(new Map());
  const dataRef = useRef(data);
  dataRef.current = data;
  const closeDialog = useCallback(() => setDialog(null), []);
  const accept = useCallback((s: Snapshot) => {
    const normalized = {
      ...blankSnapshot,
      ...s,
      downloads: s.downloads || [],
      queues: s.queues || [],
      schedules: s.schedules || [],
      browsers: s.browsers || [],
    };
    setData(normalized);
    setLoading(false);
    setError("");
    const done = normalized.downloads.find(
      (d) =>
        d.status === "completed" &&
        previous.current.has(d.id) &&
        previous.current.get(d.id) !== "completed",
    );
    if (done && localStorage.getItem("flux-notify") !== "false")
      setToast(`Descarga completada: ${done.filename}`);
    previous.current = new Map(
      normalized.downloads.map((d) => [d.id, d.status]),
    );
    setSamples((p) => [
      ...p.slice(-59),
      {
        time: Date.now(),
        speed: normalized.downloads.reduce(
          (n, d) => n + Math.max(d.speed || 0, 0),
          0,
        ),
      },
    ]);
  }, []);
  const refresh = useCallback(async () => {
    try {
      accept(await snapshot());
    } catch (e) {
      setError(String(e));
      setLoading(false);
    }
  }, [accept]);
  useEffect(() => {
    refresh();
    let off = () => {},
      offError = () => {};
    try {
      off = onSnapshot(accept);
      offError = onEngineError((m) => {
        setError(m);
        setLoading(false);
      });
    } catch (e) {
      setError(String(e));
      setLoading(false);
    }
    return () => {
      off();
      offError();
    };
  }, [accept, refresh]);
  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(""), 6000);
    return () => window.clearTimeout(timer);
  }, [toast]);
  useEffect(() => {
    const t = data.settings.theme;
    if (t === "light" || t === "dark") setTheme(t);
  }, [data.settings.theme]);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("flux-theme", theme);
  }, [theme]);
  useEffect(() => {
    const close = () => setContext(null);
    window.addEventListener("click", close);
    return () => window.removeEventListener("click", close);
  }, []);
  useEffect(() => {
    function key(e: KeyboardEvent) {
      const input = (e.target as HTMLElement)?.closest("input,textarea,select");
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "n") {
        e.preventDefault();
        setDialog("add");
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "f") {
        e.preventDefault();
        searchRef.current?.focus();
      }
      if (e.key === "Escape") {
        setDetail(null);
        setContext(null);
      }
      if (e.key === "Delete" && !input && selected.length && !dialog)
        setDialog("delete");
    }
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [selected, dialog]);
  const run = useCallback(
    async (op: string, payload: unknown = {}, message = "") => {
      setBusy(true);
      try {
        const result = await command(op, payload);
        if (message) setToast(message);
        await refresh();
        return result;
      } catch (e) {
        setToast(`No se pudo completar: ${String(e)}`);
        throw e;
      } finally {
        setBusy(false);
      }
    },
    [refresh],
  );
  const fire = (op: string, payload: unknown = {}, message = "") => {
    void run(op, payload, message).catch(() => {});
  };
  const action = (id: string, action: string) =>
    fire("downloads.action", { id, action });
  const batch = async (actionName: string) => {
    setBusy(true);
    try {
      for (const id of selected)
        await command("downloads.action", { id, action: actionName });
      if (actionName === "delete") setSelected([]);
      await refresh();
    } catch (e) {
      setToast(String(e));
    } finally {
      setBusy(false);
    }
  };
  const downloads = data.downloads;
  const active = downloads.filter((d) => activeStates.includes(d.status));
  const completed = downloads.filter((d) => d.status === "completed");
  const paused = downloads.filter((d) => d.status === "paused");
  const failed = downloads.filter((d) => d.status === "failed");
  const speed = active.reduce((n, d) => n + (d.speed || 0), 0);
  const totalBytes = downloads.reduce((n, d) => n + (d.completed || 0), 0);
  const online = !error && data.health.status === "online";
  const counts: Partial<Record<Screen, number>> = {
    active: active.length,
    completed: completed.length,
    paused: paused.length,
    failed: failed.length,
    queues: data.queues.length,
    schedules: data.schedules.filter((s) => s.enabled).length,
  };
  const visible = useMemo(() => {
    let list = [...downloads];
    if (screen === "active")
      list = list.filter((d) => activeStates.includes(d.status));
    if (screen === "completed")
      list = list.filter((d) => d.status === "completed");
    if (screen === "paused") list = list.filter((d) => d.status === "paused");
    if (screen === "failed") list = list.filter((d) => d.status === "failed");
    if (screen === "history")
      list = list.filter((d) =>
        ["completed", "cancelled", "failed"].includes(d.status),
      );
    if (filter !== "all" && screen === "dashboard")
      list = list.filter((d) =>
        filter === "active"
          ? activeStates.includes(d.status)
          : d.status === filter,
      );
    if (search.trim())
      list = list.filter((d) =>
        `${d.filename} ${d.url}`.toLowerCase().includes(search.toLowerCase()),
      );
    list.sort((a, b) =>
      sort === "name"
        ? a.filename.localeCompare(b.filename)
        : sort === "size"
          ? b.total - a.total
          : sort === "progress"
            ? percent(b) - percent(a)
            : (b.createdAt || "").localeCompare(a.createdAt || ""),
    );
    return list;
  }, [downloads, screen, search, sort, filter]);
  const allVisibleSelected =
    visible.length > 0 && visible.every((d) => selected.includes(d.id));
  const navTo = useCallback((next: Screen) => {
    setScreen(next);
    setSelected([]);
    setSearch("");
    setFilter("all");
    setDetail(null);
  }, []);
  const lastActiveRequest = useRef(0);
  useEffect(() => {
    let mounted = true;
    const showActive = () => {
      void activeDownloadsRequest().then(request => {
        if (mounted && request > lastActiveRequest.current) {
          lastActiveRequest.current = request;
          navTo("active");
        }
      }).catch(() => {});
    };
    const unsubscribe = onOpenActiveDownloads(showActive);
    showActive();
    return () => { mounted = false; unsubscribe(); };
  }, [navTo]);
  function toggleRow(id: string) {
    setSelected((p) =>
      p.includes(id) ? p.filter((x) => x !== id) : [...p, id],
    );
  }
  const toggleTheme = () => {
    const next = theme === "dark" ? "light" : "dark";
    setTheme(next);
    fire("settings.update", { ...data.settings, theme: next });
  };
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setToast("Enlace copiado");
    } catch {
      setToast("No se pudo acceder al portapapeles");
    }
  }
  const tableScreens = [
    "dashboard",
    "active",
    "completed",
    "paused",
    "failed",
    "history",
  ];
  return (
    <div
      className="app-shell"
      onDragOver={(e) => {
        if (
          e.dataTransfer.types.includes("text/uri-list") ||
          e.dataTransfer.types.includes("text/plain")
        )
          e.preventDefault();
      }}
      onDrop={(e) => {
        const raw =
          e.dataTransfer.getData("text/uri-list") ||
          e.dataTransfer.getData("text/plain");
        if (/^https?:\/\//im.test(raw)) {
          e.preventDefault();
          sessionStorage.setItem("flux-dropped-urls", raw);
          setDialog("add");
        }
      }}
    >
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-mark">
            <ArrowDown size={23} />
          </span>
          <div>
            <strong>
              Broken<span>Downloader</span>
            </strong>
            <small>DESKTOP MANAGER</small>
          </div>
        </div>
        <div className="workspace">
          <span className="workspace-avatar">B</span>
          <span>
            Mi espacio<small>Descargas locales</small>
          </span>
          <ChevronDown size={13} />
        </div>
        <nav aria-label="Navegación principal">
          {nav.map((group) => (
            <div className="nav-group" key={group.title}>
              <h3>{group.title}</h3>
              {group.items.map(({ id, label, icon: Icon }) => (
                <button
                  className={`nav-item ${screen === id ? "active" : ""}`}
                  key={id}
                  onClick={() => navTo(id)}
                >
                  <Icon size={17} strokeWidth={1.7} />
                  <span>{label}</span>
                  {(counts[id] || 0) > 0 && <b>{counts[id]}</b>}
                </button>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="engine-card">
            <span className={`live-dot ${online ? "online" : ""}`} />
            <div>
              <strong>
                {online
                  ? "Motor conectado"
                  : loading
                    ? "Conectando…"
                    : "Motor sin conexión"}
              </strong>
              <small>
                {online
                  ? "Listo para descargar"
                  : "Comprueba el proceso del motor"}
              </small>
            </div>
            <Zap size={15} />
          </div>
          <button
            className={`nav-item ${screen === "about" ? "active" : ""}`}
            onClick={() => navTo("about")}
          >
            <CircleHelp size={17} />
            <span>Acerca de BrokenDownloader</span>
            <span className="version">v{data.health.version || "0.7.3"}</span>
          </button>
        </div>
      </aside>
      <main className="main-shell">
        <header className="topbar">
          <div className="breadcrumb">
            Mi espacio
            <ChevronRight size={13} />
            <span>{labels[screen]}</span>
          </div>
          <div className="topbar-actions">
            <span className="local-badge">
              <ShieldCheck size={13} /> Almacenamiento local
            </span>
            <button
              className="icon-button"
              onClick={toggleTheme}
              title={
                theme === "dark"
                  ? "Cambiar a tema claro"
                  : "Cambiar a tema oscuro"
              }
            >
              {theme === "dark" ? <Sun size={17} /> : <Moon size={17} />}
            </button>
            <button
              className={`icon-button ${notify ? "" : "muted"}`}
              title={
                notify
                  ? "Desactivar avisos de finalización"
                  : "Activar avisos de finalización"
              }
              onClick={() => {
                setNotify(!notify);
                localStorage.setItem("flux-notify", String(!notify));
                setToast(!notify ? "Avisos activados" : "Avisos desactivados");
              }}
            >
              <Bell size={17} />
            </button>
            <span className="profile-avatar">B</span>
          </div>
        </header>
        <div className="page-scroll">
          <div className="page-container">
            {error && (
              <div className="connection-banner" role="alert">
                <XCircle size={16} />
                <div>
                  <strong>
                    No se pudo conectar con el motor de descargas.
                  </strong>
                  <span>
                    Las descargas se mostrarán al restablecer la conexión.
                  </span>
                  <details>
                    <summary>Ver detalle</summary>
                    <code>{error}</code>
                  </details>
                </div>
                <Button icon={RefreshCw} onClick={refresh} disabled={busy}>
                  Reconectar
                </Button>
              </div>
            )}
            <div className="page-heading">
              <div>
                <div className="eyebrow">
                  {screen === "dashboard"
                    ? "TU CENTRO DE DESCARGAS"
                    : "BROKENDOWNLOADER"}
                </div>
                <h1>
                  {labels[screen]}
                  <span className="heading-dot">.</span>
                </h1>
                <p>
                  {screen === "dashboard"
                    ? "Todo en su lugar. Cada descarga, bajo control."
                    : screen === "browsers"
                      ? "Conecta tu navegador y envía tus enlaces a BrokenDownloader."
                      : screen === "queues"
                        ? "Agrupa tus archivos y decide qué se descarga primero."
                        : screen === "schedules"
                          ? "Elige el momento. BrokenDownloader se ocupa del resto."
                          : screen === "settings"
                            ? "Un espacio que funciona a tu manera."
                            : screen === "connections"
                              ? "Equilibra la velocidad y el uso de tu conexión."
                              : screen === "folders"
                                ? "Un destino claro para cada archivo."
                                : screen === "stats"
                                  ? "Tu actividad de transferencia, en tiempo real."
                                  : screen === "about"
                                    ? "Una forma más tranquila de descargar."
                                    : "Consulta, organiza y administra tus archivos."}
                </p>
              </div>
              <div className="heading-actions">
                {tableScreens.includes(screen) && (
                  <Button
                    icon={Plus}
                    variant="primary"
                    onClick={() => setDialog("add")}
                    disabled={busy}
                  >
                    Nueva descarga <kbd>Ctrl N</kbd>
                  </Button>
                )}
                {screen === "queues" && (
                  <Button
                    icon={Plus}
                    variant="primary"
                    onClick={() => {
                      setQueueEdit(null);
                      setDialog("queue");
                    }}
                  >
                    Nueva cola
                  </Button>
                )}
                {screen === "schedules" && (
                  <Button
                    icon={Plus}
                    variant="primary"
                    onClick={() => {
                      setScheduleEdit(null);
                      setDialog("schedule");
                    }}
                    disabled={!data.queues.length}
                  >
                    Programar descarga
                  </Button>
                )}
                {screen === "browsers" && (
                  <Button
                    icon={RefreshCw}
                    onClick={() =>
                      fire(
                        "browsers.scan",
                        {},
                        "Detección de navegadores actualizada",
                      )
                    }
                    disabled={busy}
                  >
                    Detectar navegadores
                  </Button>
                )}
              </div>
            </div>
            {screen === "dashboard" && (
              <>
                <div className="metrics-grid">
                  <Metric
                    title="DESCARGANDO"
                    value={String(active.length)}
                    unit={
                      active.length === 1
                        ? "archivo activo"
                        : "archivos activos"
                    }
                    icon={ArrowDownToLine}
                    trend={online ? "Motor en línea" : "Esperando conexión"}
                    tone="blue"
                  />
                  <Metric
                    title="VELOCIDAD ACTUAL"
                    value={bytes(speed).split(" ")[0]}
                    unit={`${bytes(speed).split(" ")[1]}/s`}
                    icon={Zap}
                    trend={
                      speed > 0
                        ? "Transferencia en curso"
                        : "Sin transferencias activas"
                    }
                    tone="green"
                  />
                  <Metric
                    title="COMPLETADAS"
                    value={String(completed.length)}
                    unit="archivos"
                    icon={CheckCheck}
                    trend={`${bytes(completed.reduce((n, d) => n + d.completed, 0))} descargados`}
                    tone="purple"
                  />
                  <Metric
                    title="EN PAUSA / COLA"
                    value={String(
                      paused.length +
                        downloads.filter((d) => d.status === "queued").length,
                    )}
                    unit="archivos"
                    icon={Clock3}
                    trend="Continúa cuando lo necesites"
                    tone="amber"
                  />
                </div>
                <div className="overview-row">
                  <section className="panel throughput-panel">
                    <div className="panel-header">
                      <div>
                        <h2>
                          <Activity size={15} />
                          Actividad de transferencia
                        </h2>
                        <p>Velocidad combinada de tus descargas</p>
                      </div>
                      <span className="subtle-badge">
                        <span className="live-dot online" /> En vivo
                      </span>
                    </div>
                    <Sparkline samples={samples} />
                  </section>
                  <section className="panel quick-panel">
                    <span className="quick-icon">
                      <Link2 size={22} />
                    </span>
                    <h2>Un enlace. Un nuevo archivo.</h2>
                    <p>
                      Pega una URL o arrástrala a esta ventana para empezar.
                    </p>
                    <button onClick={() => setDialog("add")}>
                      Añadir enlace <ChevronRight size={15} />
                    </button>
                    <div className="shortcut-hint">
                      <kbd>Ctrl</kbd>
                      <span>+</span>
                      <kbd>N</kbd>
                      <span>para una nueva descarga</span>
                    </div>
                  </section>
                </div>
              </>
            )}
            {screen === "history" && <BrowserDownloadHistory />}
            {screen === "dashboard" && <BrowserTransfers
              groups={data.browserDownloads ?? []}
              busy={busy}
              onAction={(browser, profile, id, action) => fire("browser.downloads.action", { browser, profile, id, action }, "Acción enviada al navegador")}
            />}
            {tableScreens.includes(screen) && (
              <section className="panel downloads-panel">
                <div className="download-heading">
                  <h2>
                    {screen === "dashboard" ? "Tus descargas" : labels[screen]}{" "}
                    <span className="count-pill">{visible.length}</span>
                  </h2>
                  <div className="list-tools">
                    <label className="search-box">
                      <Search size={15} />
                      <input
                        ref={searchRef}
                        placeholder="Buscar archivos o enlaces…"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                      />
                      <kbd>Ctrl F</kbd>
                    </label>
                    <label className="sort-box">
                      <ArrowUpDown size={14} />
                      <select
                        aria-label="Ordenar descargas"
                        value={sort}
                        onChange={(e) => setSort(e.target.value)}
                      >
                        <option value="newest">Más recientes</option>
                        <option value="name">Nombre A–Z</option>
                        <option value="size">Mayor tamaño</option>
                        <option value="progress">Mayor progreso</option>
                      </select>
                    </label>
                    <button
                      className="icon-button"
                      title="Actualizar"
                      onClick={refresh}
                    >
                      <RefreshCw size={16} className={loading ? "spin" : ""} />
                    </button>
                  </div>
                </div>
                {screen === "dashboard" && (
                  <div className="list-tabs">
                    {[
                      { id: "all", label: "Todas", count: downloads.length },
                      { id: "active", label: "En curso", count: active.length },
                      {
                        id: "completed",
                        label: "Completadas",
                        count: completed.length,
                      },
                      { id: "paused", label: "Pausadas", count: paused.length },
                    ].map((t) => (
                      <button
                        className={filter === t.id ? "selected" : ""}
                        onClick={() => {
                          setFilter(t.id);
                          setSelected([]);
                        }}
                        key={t.id}
                      >
                        {t.label}
                        <span>{t.count}</span>
                      </button>
                    ))}
                  </div>
                )}
                {selected.length > 0 && (
                  <div className="selection-bar">
                    <span>
                      <Check size={14} />
                      {selected.length} seleccionada
                      {selected.length === 1 ? "" : "s"}
                    </span>
                    <Button
                      icon={Play}
                      onClick={() => void batch("resume")}
                      disabled={busy}
                    >
                      Continuar
                    </Button>
                    <Button
                      icon={Pause}
                      onClick={() => void batch("pause")}
                      disabled={busy}
                    >
                      Pausar
                    </Button>
                    <Button
                      icon={Trash2}
                      variant="danger-text"
                      onClick={() => setDialog("delete")}
                      disabled={busy}
                    >
                      Eliminar
                    </Button>
                    <button
                      className="icon-button"
                      onClick={() => setSelected([])}
                      aria-label="Deseleccionar"
                    >
                      <X size={15} />
                    </button>
                  </div>
                )}
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th className="checkbox-cell">
                          <input
                            aria-label="Seleccionar todos los archivos visibles"
                            type="checkbox"
                            checked={allVisibleSelected}
                            onChange={() =>
                              setSelected(
                                allVisibleSelected
                                  ? selected.filter(
                                      (id) => !visible.some((d) => d.id === id),
                                    )
                                  : [
                                      ...new Set([
                                        ...selected,
                                        ...visible.map((d) => d.id),
                                      ]),
                                    ],
                              )
                            }
                          />
                        </th>
                        <th>ARCHIVO</th>
                        <th>ESTADO</th>
                        <th className="progress-column">PROGRESO</th>
                        <th>VELOCIDAD</th>
                        <th>RESTANTE</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {visible.map((d) => (
                        <tr
                          className={
                            selected.includes(d.id) ? "row-selected" : ""
                          }
                          key={d.id}
                          onDoubleClick={() => setDetail(d)}
                          onContextMenu={(e) => {
                            e.preventDefault();
                            setContext({
                              x: Math.min(e.clientX, window.innerWidth - 230),
                              y: Math.min(e.clientY, window.innerHeight - 280),
                              download: d,
                            });
                          }}
                        >
                          <td className="checkbox-cell">
                            <input
                              type="checkbox"
                              aria-label={`Seleccionar ${d.filename}`}
                              checked={selected.includes(d.id)}
                              onChange={() => toggleRow(d.id)}
                            />
                          </td>
                          <td className="name-cell">
                            <FileBadge name={d.filename} />
                            <button
                              className="file-name"
                              onClick={() => setDetail(d)}
                            >
                              <strong title={d.filename}>
                                {d.filename || "Resolviendo nombre…"}
                              </strong>
                              <span>
                                {bytes(d.total)}
                                <i /> {safeHost(d.url)}
                              </span>
                            </button>
                          </td>
                          <td>
                            <Status state={d.status} />
                          </td>
                          <td>
                            <div className="progress-label">
                              <span>{percent(d).toFixed(0)}%</span>
                              <small>
                                {bytes(d.completed)} /{" "}
                                {d.total > 0 ? bytes(d.total) : "—"}
                              </small>
                            </div>
                            <div className={`progress-track ${d.status}`}>
                              <span style={{ width: `${percent(d)}%` }} />
                            </div>
                          </td>
                          <td className="mono speed-cell">
                            {activeStates.includes(d.status) && d.speed > 0
                              ? `${bytes(d.speed)}/s`
                              : "—"}
                          </td>
                          <td className="muted mono">
                            {activeStates.includes(d.status) && d.speed > 0
                              ? elapsed(
                                  d.eta >= 0
                                    ? d.eta
                                    : (d.total - d.completed) / d.speed,
                                )
                              : "—"}
                          </td>
                          <td>
                            <div className="row-actions">
                              {activeStates.includes(d.status) ? (
                                <button
                                  className="icon-button"
                                  onClick={() => action(d.id, "pause")}
                                  title="Pausar"
                                >
                                  <Pause size={15} />
                                </button>
                              ) : ["paused", "queued"].includes(d.status) ? (
                                <button
                                  className="icon-button"
                                  onClick={() => action(d.id, "resume")}
                                  title="Continuar"
                                >
                                  <Play size={15} />
                                </button>
                              ) : d.status === "failed" ? (
                                <button
                                  className="icon-button"
                                  onClick={() => action(d.id, "retry")}
                                  title="Reintentar"
                                >
                                  <RefreshCw size={15} />
                                </button>
                              ) : (
                                <button
                                  className="icon-button"
                                  onClick={() =>
                                    fire("folders.open", { id: d.id })
                                  }
                                  title="Abrir carpeta"
                                >
                                  <FolderOpen size={15} />
                                </button>
                              )}
                              <button
                                className="icon-button"
                                title="Más opciones"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  setContext({
                                    x: Math.min(
                                      e.clientX,
                                      window.innerWidth - 230,
                                    ),
                                    y: Math.min(
                                      e.clientY,
                                      window.innerHeight - 280,
                                    ),
                                    download: d,
                                  });
                                }}
                              >
                                <MoreHorizontal size={17} />
                              </button>
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {!visible.length && (
                    <Empty
                      icon={
                        loading
                          ? LoaderCircle
                          : screen === "failed"
                            ? CheckCircle2
                            : screen === "completed"
                              ? CheckCheck
                              : Download
                      }
                      title={
                        loading
                          ? "Conectando con tu espacio…"
                          : search
                            ? "No encontramos esos archivos"
                            : screen === "failed"
                              ? "Todo en orden"
                              : screen === "completed"
                                ? "Aquí llegarán tus archivos"
                                : screen === "paused"
                                  ? "Sin descargas en pausa"
                                  : screen === "active"
                                    ? "Tu conexión se toma un respiro"
                                    : screen === "history"
                                      ? "Tu historial comienza aquí"
                                      : "Tu próxima descarga empieza aquí"
                      }
                      description={
                        loading
                          ? "Estamos consultando el motor local."
                          : search
                            ? "Prueba con otro nombre o con parte del enlace."
                            : screen === "failed"
                              ? "Las descargas con errores aparecerán aquí para que puedas reintentarlas."
                              : screen === "completed"
                                ? "Los archivos terminados se mostrarán en esta vista."
                                : screen === "paused"
                                  ? "Puedes pausar una transferencia y continuarla más tarde."
                                  : screen === "active"
                                    ? "Añade un enlace para iniciar una transferencia."
                                    : "Añade un enlace y deja que BrokenDownloader se ocupe del archivo."
                      }
                      action={
                        !search &&
                        !loading && (
                          <Button icon={Plus} onClick={() => setDialog("add")}>
                            Añadir primera descarga
                          </Button>
                        )
                      }
                    />
                  )}
                </div>
                <footer className="table-footer">
                  <span>
                    {visible.length} archivo{visible.length === 1 ? "" : "s"}
                    <i />
                    {bytes(visible.reduce((n, d) => n + d.total, 0))} en total
                  </span>
                  <span>
                    <Info size={12} /> Doble clic para ver los detalles
                  </span>
                </footer>
              </section>
            )}
            {screen === "queues" && (
              <>
                <div className="info-strip">
                  <ListOrdered size={18} />
                  <div>
                    <strong>Una cola para cada prioridad</strong>
                    <p>
                      Selecciona los archivos de cada grupo y limita cuántos se
                      descargan a la vez.
                    </p>
                  </div>
                </div>
                {!data.queues.length ? (
                  <section className="panel">
                    <Empty
                      icon={ListOrdered}
                      title="Organiza tu primera cola"
                      description="Agrupa varias descargas y ejecútalas al ritmo que elijas."
                      action={
                        <Button
                          icon={Plus}
                          onClick={() => {
                            setQueueEdit(null);
                            setDialog("queue");
                          }}
                        >
                          Crear una cola
                        </Button>
                      }
                    />
                  </section>
                ) : (
                  <div className="cards-grid">
                    {data.queues.map((q) => {
                      const jobs = downloads.filter((d) =>
                        q.downloadIds?.includes(d.id),
                      );
                      return (
                        <section className="panel queue-card" key={q.id}>
                          <div className="card-topline">
                            <span className="square-icon">
                              <ListOrdered size={21} />
                            </span>
                            <button
                              className="icon-button"
                              title="Editar cola"
                              onClick={() => {
                                setQueueEdit(q);
                                setDialog("queue");
                              }}
                            >
                              <Settings2 size={17} />
                            </button>
                          </div>
                          <h2>{q.name}</h2>
                          <p>
                            {q.downloadIds?.length || 0} archivos ·{" "}
                            {q.concurrency} simultáneo
                            {q.concurrency === 1 ? "" : "s"}
                          </p>
                          <div className="queue-summary">
                            <span>
                              <i className="live-dot online" />
                              {
                                jobs.filter((d) =>
                                  activeStates.includes(d.status),
                                ).length
                              }{" "}
                              en curso
                            </span>
                            <span>
                              <CheckCircle2 size={13} />
                              {
                                jobs.filter((d) => d.status === "completed")
                                  .length
                              }{" "}
                              completados
                            </span>
                          </div>
                          <div className="queue-files">
                            {jobs.slice(0, 3).map((d) => (
                              <div key={d.id}>
                                <File size={13} />
                                <span>{d.filename}</span>
                                <Status state={d.status} />
                              </div>
                            ))}
                            {jobs.length === 0 && (
                              <small>
                                Aún no has añadido archivos a esta cola.
                              </small>
                            )}
                          </div>
                          <div className="card-actions">
                            <Button
                              icon={Play}
                              variant="primary"
                              onClick={() =>
                                fire("queues.action", {
                                  id: q.id,
                                  action: "start",
                                })
                              }
                              disabled={busy}
                            >
                              Iniciar cola
                            </Button>
                            <Button
                              icon={Pause}
                              onClick={() =>
                                fire("queues.action", {
                                  id: q.id,
                                  action: "pause",
                                })
                              }
                              disabled={busy}
                            >
                              Pausar
                            </Button>
                            <Button
                              icon={Trash2}
                              variant="icon danger-text"
                              title="Eliminar cola"
                              onClick={() => {
                                if (
                                  window.confirm(
                                    `¿Eliminar la cola «${q.name}»? Tus archivos se conservarán.`,
                                  )
                                )
                                  fire("queues.action", {
                                    id: q.id,
                                    action: "delete",
                                  });
                              }}
                            />
                          </div>
                        </section>
                      );
                    })}
                  </div>
                )}
              </>
            )}
            {screen === "schedules" && (
              <>
                <div className="info-strip">
                  <Clock3 size={18} />
                  <div>
                    <strong>
                      A tiempo, incluso cuando estás haciendo otra cosa
                    </strong>
                    <p>
                      Mantén el motor de BrokenDownloader en ejecución para que se activen
                      tus horarios.
                    </p>
                  </div>
                </div>
                {!data.schedules.length ? (
                  <section className="panel">
                    <Empty
                      icon={CalendarClock}
                      title="Haz espacio para después"
                      description={
                        data.queues.length
                          ? "Programa una cola para una fecha o repítela cada día."
                          : "Crea primero una cola de descarga para poder asignarle un horario."
                      }
                      action={
                        <Button
                          icon={Plus}
                          onClick={() => {
                            if (!data.queues.length) {
                              navTo("queues");
                              return;
                            }
                            setScheduleEdit(null);
                            setDialog("schedule");
                          }}
                        >
                          {data.queues.length
                            ? "Crear programación"
                            : "Ir a colas"}
                        </Button>
                      }
                    />
                  </section>
                ) : (
                  <div className="schedule-list">
                    {data.schedules.map((s) => (
                      <section className="panel schedule-card" key={s.id}>
                        <span className="square-icon">
                          <CalendarClock size={22} />
                        </span>
                        <div className="schedule-description">
                          <h2>{s.name}</h2>
                          <p>
                            {data.queues.find((q) => q.id === s.queueId)
                              ?.name || "Cola no disponible"}
                            <i />
                            {s.kind === "daily" ? "Todos los días" : "Una vez"}
                            <i />
                            {s.timezone || "Hora local"}
                          </p>
                          <div>
                            <Clock3 size={13} />
                            {s.startAt}
                            {s.endAt ? ` → ${s.endAt}` : ""}
                            {s.lastRunAt && (
                              <small>
                                Última ejecución:{" "}
                                {new Date(s.lastRunAt).toLocaleString("es-PE")}
                              </small>
                            )}
                          </div>
                        </div>
                        <label className="toggle">
                          <input
                            type="checkbox"
                            checked={s.enabled}
                            onChange={() =>
                              fire("schedules.save", {
                                ...s,
                                enabled: !s.enabled,
                              })
                            }
                          />
                          <span />
                          <small>{s.enabled ? "Activa" : "Inactiva"}</small>
                        </label>
                        <Button
                          icon={Settings2}
                          onClick={() => {
                            setScheduleEdit(s);
                            setDialog("schedule");
                          }}
                        >
                          Editar
                        </Button>
                        <Button
                          icon={Trash2}
                          variant="icon danger-text"
                          title="Eliminar programación"
                          onClick={() => {
                            if (window.confirm(`¿Eliminar «${s.name}»?`))
                              fire("schedules.delete", { id: s.id });
                          }}
                        />
                      </section>
                    ))}
                  </div>
                )}
              </>
            )}
            {(screen === "settings" || screen === "connections") && (
              <SettingsScreen
                key={screen}
                connectionOnly={screen === "connections"}
                settings={data.settings}
                busy={busy}
                onSave={async (s) => {
                  await run("settings.update", s, "Preferencias guardadas");
                }}
                onBackup={() =>
                  fire("database.backup", {}, "Copia de seguridad creada")
                }
                onDirectory={chooseDirectory}
              />
            )}
            {screen === "folders" && (
              <>
                <section className="panel folder-main">
                  <span className="folder-hero">
                    <FolderOpen size={36} strokeWidth={1.4} />
                  </span>
                  <div>
                    <span className="eyebrow">DESTINO PREDETERMINADO</span>
                    <h2>
                      {data.settings.downloadDirectory || "Sin configurar"}
                    </h2>
                    <p>
                      Los nuevos archivos se guardarán aquí, salvo que elijas
                      otro destino.
                    </p>
                  </div>
                  <Button
                    icon={FolderOpen}
                    onClick={() =>
                      fire("folders.open", {
                        path: data.settings.downloadDirectory,
                      })
                    }
                    disabled={!data.settings.downloadDirectory}
                  >
                    Abrir carpeta
                  </Button>
                  <Button icon={Settings2} onClick={() => navTo("settings")}>
                    Cambiar
                  </Button>
                </section>
                <section className="panel">
                  <div className="panel-header">
                    <div>
                      <h2>Carpetas utilizadas</h2>
                      <p>Destinos de tus descargas registradas</p>
                    </div>
                    <Folder size={17} />
                  </div>
                  {[
                    ...new Set(
                      downloads.map((d) => d.directory).filter(Boolean),
                    ),
                  ].map((path) => (
                    <div className="folder-row" key={path}>
                      <Folder size={19} />
                      <div>
                        <strong>{path}</strong>
                        <span>
                          {downloads.filter((d) => d.directory === path).length}{" "}
                          archivos ·{" "}
                          {bytes(
                            downloads
                              .filter((d) => d.directory === path)
                              .reduce((n, d) => n + d.completed, 0),
                          )}
                        </span>
                      </div>
                      <Button
                        icon={ExternalLink}
                        onClick={() =>
                          fire("folders.open", {
                            id: downloads.find((d) => d.directory === path)?.id,
                          })
                        }
                      >
                        Abrir
                      </Button>
                    </div>
                  ))}
                  {!downloads.length && (
                    <Empty
                      icon={Folder}
                      title="Cada archivo encontrará su lugar"
                      description="Cuando descargues archivos, verás aquí sus carpetas de destino."
                    />
                  )}
                </section>
              </>
            )}
            {screen === "browsers" && (
              <>
                <div className="browser-steps">
                  {[
                    {
                      n: "01",
                      title: "Detecta tu navegador",
                      text: "Busca las instalaciones disponibles.",
                    },
                    {
                      n: "02",
                      title: "Activa la extensión",
                      text: "Carga la extensión de BrokenDownloader en el navegador.",
                    },
                    {
                      n: "03",
                      title: "Conecta con BrokenDownloader",
                      text: "Registra su ID y comprueba la conexión.",
                    },
                  ].map((s) => (
                    <div key={s.n}>
                      <b>{s.n}</b>
                      <div>
                        <strong>{s.title}</strong>
                        <p>{s.text}</p>
                      </div>
                    </div>
                  ))}
                </div>
                <div className="cards-grid browser-grid">
                  {data.browsers.map((b) => (
                    <section className="panel browser-card" key={b.id}>
                      <div className="card-topline">
                        <span className={`browser-symbol browser-${b.family}`}>
                          <Globe2 size={25} />
                        </span>
                        <span
                          className={`connection-state ${b.compatibility === "connected" ? "connected" : b.hostRegistered ? "pending" : ""}`}
                        >
                          <i />
                          {b.compatibility === "unsupported"
                            ? "No compatible"
                            : b.compatibility === "connected"
                              ? "Conectado"
                              : b.hostRegistered
                                ? "Esperando extensión"
                                : b.detected
                                  ? "Detectado"
                                  : "No detectado"}
                        </span>
                      </div>
                      <h2>{b.name}</h2>
                      <span className="browser-family">
                        {b.family === "chromium"
                          ? "Basado en Chromium"
                          : b.family === "firefox"
                            ? "Familia Firefox"
                            : b.family}
                      </span>
                      <dl className="browser-facts">
                        <div>
                          <dt>Instalación</dt>
                          <dd>
                            {b.detected
                              ? "Disponible"
                              : b.manual
                                ? "Ruta manual"
                                : "No encontrada"}
                          </dd>
                        </div>
                        <div>
                          <dt>Host de BrokenDownloader</dt>
                          <dd>
                            {b.hostRegistered ? "Registrado" : "Sin registrar"}
                          </dd>
                        </div>
                        <div>
                          <dt>Extensión</dt>
                          <dd>
                            {b.compatibility === "connected"
                              ? "Conexión verificada"
                              : b.extensionState || "Sin verificar"}
                          </dd>
                        </div>
                      </dl>
                      {b.executable && (
                        <p className="path-text" title={b.executable}>
                          {b.executable}
                        </p>
                      )}
                      {b.note && <p className="browser-note">{b.note}</p>}
                      <div className="card-actions">
                        {b.detected && b.family !== "unsupported" && (
                          <Button
                            icon={ExternalLink}
                            onClick={() =>
                              void openExtensionPage(b.id).catch((e) =>
                                setToast(String(e)),
                              )
                            }
                          >
                            Extensiones
                          </Button>
                        )}
                        <Button
                          disabled={b.family === "unsupported"}
                          icon={b.hostRegistered ? Settings2 : Link2}
                          variant={b.detected ? "primary" : ""}
                          onClick={() => {
                            setBrowserEdit(b);
                            setDialog("browser");
                          }}
                        >
                          Configurar
                        </Button>
                        {b.hostRegistered && (
                          <Button
                            onClick={() =>
                              fire(
                                "browsers.disconnect",
                                { browserId: b.id },
                                "Registro de BrokenDownloader desconectado",
                              )
                            }
                          >
                            Desconectar
                          </Button>
                        )}
                      </div>
                    </section>
                  ))}
                </div>
                {!data.browsers.length && (
                  <section className="panel">
                    <Empty
                      icon={Globe2}
                      title="Encuentra tu navegador"
                      description="Detecta las instalaciones locales para configurar la extensión de BrokenDownloader."
                      action={
                        <Button
                          icon={Search}
                          onClick={() => fire("browsers.scan")}
                        >
                          Detectar navegadores
                        </Button>
                      }
                    />
                  </section>
                )}
                <div className="note-panel">
                  <Info size={17} />
                  <div>
                    <strong>La conexión se comprueba por separado</strong>
                    <p>
                      Registrar el host prepara la integración. El estado
                      cambiará a «Conectado» cuando la extensión se comunique
                      con BrokenDownloader.
                    </p>
                  </div>
                </div>
              </>
            )}
            {screen === "stats" && (
              <>
                <div className="metrics-grid">
                  <Metric
                    title="BYTES REGISTRADOS"
                    value={bytes(totalBytes).split(" ")[0]}
                    unit={bytes(totalBytes).split(" ")[1]}
                    icon={HardDrive}
                    tone="blue"
                    trend="Avance conservado en el historial"
                  />
                  <Metric
                    title="DESCARGAS"
                    value={String(downloads.length)}
                    unit="registros"
                    icon={Download}
                    tone="purple"
                    trend={`${completed.length} completadas`}
                  />
                  <Metric
                    title="PICO DE SESIÓN"
                    value={
                      bytes(Math.max(...samples.map((s) => s.speed), 0)).split(
                        " ",
                      )[0]
                    }
                    unit={`${bytes(Math.max(...samples.map((s) => s.speed), 0)).split(" ")[1]}/s`}
                    icon={Gauge}
                    tone="green"
                    trend="Desde que abriste esta ventana"
                  />
                  <Metric
                    title="CON ERRORES"
                    value={String(failed.length)}
                    unit="archivos"
                    icon={Info}
                    tone="amber"
                    trend="Consulta el detalle para reintentar"
                  />
                </div>
                <section className="panel">
                  <div className="panel-header">
                    <div>
                      <h2>Velocidad de transferencia</h2>
                      <p>Muestras reales de la sesión actual</p>
                    </div>
                    <span className="subtle-badge">Últimas 60 muestras</span>
                  </div>
                  <Sparkline samples={samples} large />
                </section>
                <div className="stats-bottom">
                  <section className="panel">
                    <div className="panel-header">
                      <h2>Por estado</h2>
                    </div>
                    {[
                      "completed",
                      "downloading",
                      "queued",
                      "paused",
                      "failed",
                      "cancelled",
                    ].map((state) => {
                      const n = downloads.filter(
                        (d) => d.status === state,
                      ).length;
                      return (
                        <div className="state-stat" key={state}>
                          <Status state={state} />
                          <div className="progress-track">
                            <span
                              style={{
                                width: `${downloads.length ? (n / downloads.length) * 100 : 0}%`,
                              }}
                            />
                          </div>
                          <b>{n}</b>
                        </div>
                      );
                    })}
                  </section>
                  <section className="panel stats-note">
                    <ShieldCheck size={31} />
                    <h2>Tu actividad se queda contigo</h2>
                    <p>
                      BrokenDownloader conserva el estado de tus descargas localmente. Estos
                      totales provienen de los registros disponibles en tu
                      espacio.
                    </p>
                    <Button icon={History} onClick={() => navTo("history")}>
                      Ver historial
                    </Button>
                  </section>
                </div>
              </>
            )}
            {screen === "about" && (
              <section className="panel about-panel">
                <span className="brand-mark large-mark">
                  <ArrowDown size={47} />
                </span>
                <span className="eyebrow">TUS DESCARGAS, BAJO CONTROL</span>
                <h2>
                  BrokenDownloader<span>.</span>
                </h2>
                <p>
                  Un gestor de descargas para Windows que te ayuda a transferir,
                  pausar, organizar y continuar.
                </p>
                <span className="release-badge">
                  Versión {data.health.version || "0.7.3"}
                </span>
                <div className="about-values">
                  <div>
                    <Zap size={21} />
                    <strong>Tu ritmo</strong>
                    <p>Conexiones y velocidad configurables.</p>
                  </div>
                  <div>
                    <ShieldCheck size={21} />
                    <strong>Tu espacio</strong>
                    <p>Estado de descarga guardado localmente.</p>
                  </div>
                  <div>
                    <ListOrdered size={21} />
                    <strong>Tu orden</strong>
                    <p>Colas, horarios y destinos claros.</p>
                  </div>
                </div>
                <p className="about-footnote">
                  Aplicación independiente. BrokenDownloader no está afiliado con Internet
                  Download Manager ni con Tonec.
                </p>
              </section>
            )}
            <div className="page-footnote">
              <span>
                <ShieldCheck size={12} /> Tus archivos. Tu espacio.
              </span>
              <span>BrokenDownloader</span>
            </div>
          </div>
        </div>
        <footer className="statusbar">
          <span>
            <span className={`live-dot ${online ? "online" : ""}`} />
            {online
              ? "Motor conectado"
              : loading
                ? "Conectando"
                : "Sin conexión"}
          </span>
          <span>
            <ArrowDown size={12} />
            {bytes(speed)}/s
          </span>
          <span>
            <Download size={12} />
            {active.length} activas
          </span>
          <span className="statusbar-right">
            {selected.length ? `${selected.length} seleccionadas` : "Listo"}
            <span className="status-divider" />
            UTF-8
            <Zap size={12} />
          </span>
        </footer>
      </main>
      {toast && (
        <div className="toast" role="status">
          <CheckCircle2 size={18} />
          <span>{toast}</span>
          <button
            className="icon-button"
            aria-label="Cerrar aviso"
            onClick={() => setToast("")}
          >
            <X size={14} />
          </button>
        </div>
      )}
      {context && (
        <div
          className="context-menu"
          style={{ left: context.x, top: context.y }}
        >
          <small>{context.download.filename}</small>
          <button onClick={() => setDetail(context.download)}>
            <Info size={15} />
            Ver detalles
          </button>
          {activeStates.includes(context.download.status) ? (
            <button onClick={() => action(context.download.id, "pause")}>
              <Pause size={15} />
              Pausar descarga
            </button>
          ) : (
            context.download.status !== "completed" && (
              <button
                onClick={() =>
                  action(
                    context.download.id,
                    context.download.status === "failed" ? "retry" : "resume",
                  )
                }
              >
                <Play size={15} />
                Continuar / reintentar
              </button>
            )
          )}
          <button onClick={() => void copy(context.download.url)}>
            <Copy size={15} />
            Copiar enlace
          </button>
          <button
            onClick={() => fire("folders.open", { id: context.download.id })}
          >
            <FolderOpen size={15} />
            Abrir carpeta
          </button>
          <hr />
          {context.download.status !== "completed" && (
            <button
              onClick={() => {
                if (
                  window.confirm(
                    "¿Descartar las partes y descargar desde cero?",
                  )
                )
                  action(context.download.id, "restart");
              }}
            >
              Reiniciar desde cero
            </button>
          )}
          <button
            onClick={() => {
              if (
                window.confirm(
                  "¿Cancelar y descartar las partes de esta descarga?",
                )
              )
                action(context.download.id, "cancel");
            }}
          >
            <XCircle size={15} />
            Cancelar transferencia
          </button>
          <button
            className="danger-text"
            onClick={() => {
              setSelected([context.download.id]);
              setDialog("delete");
            }}
          >
            <Trash2 size={15} />
            Eliminar registro
          </button>
        </div>
      )}
      {dialog === "add" && (
        <Modal
          title="Nueva descarga"
          subtitle="Pega un enlace directo a un archivo. Para videos de YouTube, elige el formato desde la extensión del navegador."
          onClose={closeDialog}
        >
          <AddForm
            settings={data.settings}
            busy={busy}
            onClose={closeDialog}
            onSubmit={async (values) => {
              await run("downloads.add", values, "Descarga añadida");
              setDialog(null);
            }}
          />
        </Modal>
      )}
      {dialog === "queue" && (
        <Modal
          title={queueEdit ? "Editar cola" : "Nueva cola"}
          subtitle="Agrupa tus archivos y elige cuántos descargar a la vez."
          onClose={closeDialog}
          wide
        >
          <QueueForm
            queue={queueEdit}
            downloads={downloads}
            busy={busy}
            onClose={closeDialog}
            onSubmit={async (value) => {
              await run("queues.save", value, "Cola guardada");
              setDialog(null);
            }}
          />
        </Modal>
      )}
      {dialog === "schedule" && (
        <Modal
          title={scheduleEdit ? "Editar programación" : "Programar una cola"}
          subtitle="Una fecha concreta o una rutina diaria."
          onClose={closeDialog}
        >
          <ScheduleForm
            schedule={scheduleEdit}
            queues={data.queues}
            busy={busy}
            onClose={closeDialog}
            onSubmit={async (value) => {
              await run("schedules.save", value, "Programación guardada");
              setDialog(null);
            }}
          />
        </Modal>
      )}
      {dialog === "browser" && browserEdit && (
        <Modal
          title={`Conectar ${browserEdit.name}`}
          subtitle="Configura el puente entre tu navegador y BrokenDownloader."
          onClose={closeDialog}
        >
          <BrowserForm
            browser={browserEdit}
            busy={busy}
            onClose={closeDialog}
            onSubmit={async (op, payload) => {
              await run(op, payload, "Configuración del navegador actualizada");
              setDialog(null);
            }}
          />
        </Modal>
      )}
      {dialog === "delete" && (
        <Modal
          title="Eliminar registros"
          subtitle={`${selected.length} descarga${selected.length === 1 ? "" : "s"} seleccionada${selected.length === 1 ? "" : "s"}`}
          onClose={closeDialog}
        >
          <div className="modal-body">
            <div className="delete-callout">
              <Trash2 size={23} />
              <p>
                Se eliminarán estos registros y su estado de reanudación. Los
                archivos terminados se conservarán en sus carpetas.
              </p>
            </div>
            <p className="muted">
              Las transferencias seleccionadas dejarán de ejecutarse.
            </p>
          </div>
          <div className="modal-footer">
            <Button onClick={closeDialog}>Conservar registros</Button>
            <Button
              icon={Trash2}
              variant="danger"
              disabled={busy}
              onClick={async () => {
                await batch("delete");
                setDialog(null);
              }}
            >
              Eliminar registros
            </Button>
          </div>
        </Modal>
      )}
      {detail && (
        <DetailDrawer
          download={downloads.find((d) => d.id === detail.id) || detail}
          onClose={() => setDetail(null)}
          onAction={action}
          onOpen={(id) => fire("folders.open", { id })}
          onCopy={copy}
        />
      )}
    </div>
  );
}
