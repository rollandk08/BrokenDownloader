import { Call, Events } from "@wailsio/runtime";

export type Download = {
  id: string;
  url: string;
  stream?: string;
  finalUrl?: string;
  filename: string;
  directory: string;
  status: string;
  total: number;
  completed: number;
  eta: number;
  speed: number;
  connections?: number;
  segments?: Segment[];
  error?: string;
  createdAt?: string;
  updatedAt?: string;
  expectedSHA256?: string;
  sha256?: string;
  category?: string;
  queueId?: string;
  resumable?: boolean;
};
export type Segment = {
  id?: string;
  start: number;
  end: number;
  completed: number;
  state?: string;
};
export type Settings = {
  downloadDirectory?: string;
  temporaryDirectory?: string;
  concurrentDownloads?: number;
  connectionsPerDownload?: number;
  speedLimit?: number;
  retries?: number;
  timeoutSeconds?: number;
  theme?: string;
  minimizeToTray?: boolean;
  startWithWindows?: boolean;
  [key: string]: unknown;
};
export type Queue = {
  id: string;
  name: string;
  concurrency: number;
  downloadIds?: string[];
  createdAt?: string;
};
export type Schedule = {
  id: string;
  queueId: string;
  name: string;
  enabled: boolean;
  kind: "once" | "daily";
  startAt: string;
  endAt?: string;
  days?: string;
  timezone?: string;
  lastRunAt?: string;
  createdAt?: string;
};
export type Browser = {
  id: string;
  name: string;
  family: string;
  executable?: string;
  detected: boolean;
  manual?: boolean;
  hostRegistered?: boolean;
  extensionState?: string;
  lastHeartbeat?: string;
  extensionId?: string;
  compatibility?: string;
  note?: string;
};
export type Snapshot = {
  downloads: Download[];
  browserDownloads?: BrowserDownloadGroup[];
  settings: Settings;
  queues: Queue[];
  schedules: Schedule[];
  browsers: Browser[];
  health: {
    status: string;
    version: string;
    uptime?: number;
    [key: string]: unknown;
  };
};
export type BrowserDownloadGroup = {
  browser: string;
  profile: string;
  items: { id: number; filename: string; status: string; completed: number; total: number; startedAt?: string }[];
};
export const blankSnapshot: Snapshot = {
  downloads: [],
  settings: {},
  queues: [],
  schedules: [],
  browsers: [],
  health: { status: "offline", version: "0.2.0" },
};
function decode<T>(raw: unknown): T {
  if (typeof raw === "string") return JSON.parse(raw) as T;
  return raw as T;
}
export async function command<T = unknown>(
  operation: string,
  payload: unknown = {},
): Promise<T> {
  return decode<T>(
    await Call.ByName(
      "main.DesktopService.Command",
      operation,
      JSON.stringify(payload),
    ),
  );
}
export async function snapshot(): Promise<Snapshot> {
  return decode<Snapshot>(await Call.ByName("main.DesktopService.Snapshot"));
}
export async function chooseDirectory(): Promise<string> {
  return (await Call.ByName("main.DesktopService.ChooseDirectory")) as string;
}
export async function chooseExecutable(): Promise<string> {
  return (await Call.ByName("main.DesktopService.ChooseExecutable")) as string;
}
export function onSnapshot(fn: (s: Snapshot) => void): () => void {
  return Events.On("engine:snapshot", (e) => {
    const s = decode<Snapshot>(e.data);
    if (s && Array.isArray(s.downloads)) fn(s);
  });
}
export function onEngineError(fn: (s: string) => void): () => void {
  return Events.On("engine:error", (e) => fn(String(e.data)));
}
export function bytes(n = 0): string {
  if (n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.max(0, Math.min(Math.floor(Math.log(n) / Math.log(1024)), 4));
  return `${(n / 1024 ** i).toLocaleString("es-PE", { maximumFractionDigits: i ? 1 : 0 })} ${units[i]}`;
}
export function elapsed(n: number): string {
  if (!Number.isFinite(n) || n < 0) return "—";
  if (n < 60) return `${Math.ceil(n)} s`;
  if (n < 3600) return `${Math.floor(n / 60)} min ${Math.ceil(n % 60)} s`;
  return `${Math.floor(n / 3600)} h ${Math.ceil((n % 3600) / 60)} min`;
}
export const stateLabels: Record<string, string> = {
  queued: "En cola",
  probing: "Conectando",
  downloading: "Descargando",
  paused: "Pausada",
  retrying: "Reintentando",
  assembling: "Ensamblando",
  verifying: "Verificando",
  completed: "Completada",
  failed: "Error",
  cancelled: "Cancelada",
};
export const activeStates = [
  "downloading",
  "probing",
  "retrying",
  "assembling",
  "verifying",
];

export async function openExtensionPage(id: string): Promise<void> {
  await Call.ByName("main.DesktopService.OpenExtensionPage", id);
}

export async function openActiveDownloads(): Promise<void> {
  await Call.ByName("main.DesktopService.OpenActiveDownloads");
}

export async function activeDownloadsRequest(): Promise<number> {
  return await Call.ByName("main.DesktopService.ActiveDownloadsRequest") as number;
}

export function onOpenActiveDownloads(fn: () => void): () => void {
  return Events.On("ui:show-active", fn);
}
