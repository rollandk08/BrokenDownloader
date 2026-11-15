import { useEffect, useRef, type ReactNode } from "react";
import {
  Download,
  File,
  FileArchive,
  FileAudio,
  FileCode2,
  FileText,
  FileVideo,
  X,
  type LucideIcon,
} from "lucide-react";
import { bytes, stateLabels, type Download as DownloadJob } from "../bridge";

export type Sample = { time: number; speed: number };

export const percent = (d: DownloadJob) =>
  d.total > 0
    ? Math.max(0, Math.min(100, (d.completed / d.total) * 100))
    : d.status === "completed"
      ? 100
      : 0;

function fileStyle(name: string): { icon: LucideIcon; tone: string } {
  const ext = name.split(".").pop()?.toLowerCase() || "";
  if (["zip", "rar", "7z", "gz", "tar", "iso"].includes(ext))
    return { icon: FileArchive, tone: "amber" };
  if (["mp4", "mkv", "webm", "avi", "mov"].includes(ext))
    return { icon: FileVideo, tone: "purple" };
  if (["mp3", "wav", "flac", "aac", "ogg"].includes(ext))
    return { icon: FileAudio, tone: "pink" };
  if (["pdf", "doc", "docx", "txt"].includes(ext))
    return { icon: FileText, tone: "red" };
  if (["exe", "msi", "js", "json", "go", "ts"].includes(ext))
    return { icon: FileCode2, tone: "blue" };
  return { icon: File, tone: "blue" };
}

export function FileBadge({ name }: { name: string }) {
  const { icon: Icon, tone } = fileStyle(name);
  return (
    <span className={`file-icon ${tone}`}>
      <Icon size={20} strokeWidth={1.6} />
    </span>
  );
}

export function Status({ state }: { state: string }) {
  return (
    <span className={`state state-${state}`}>
      <i />
      {stateLabels[state] || state}
    </span>
  );
}

export function Empty({
  icon: Icon = Download,
  title,
  description,
  action,
}: {
  icon?: LucideIcon;
  title: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Icon size={29} strokeWidth={1.35} />
      </span>
      <h3>{title}</h3>
      <p>{description}</p>
      {action}
    </div>
  );
}

export function Button({
  children,
  icon: Icon,
  onClick,
  variant = "",
  disabled = false,
  title,
  type = "button",
}: {
  children?: ReactNode;
  icon?: LucideIcon;
  onClick?: () => void;
  variant?: string;
  disabled?: boolean;
  title?: string;
  type?: "button" | "submit";
}) {
  return (
    <button
      type={type}
      className={`button ${variant}`}
      onClick={onClick}
      disabled={disabled}
      title={title}
    >
      {Icon && <Icon size={15} />} {children}
    </button>
  );
}

export function Modal({
  title,
  subtitle,
  children,
  onClose,
  wide = false,
}: {
  title: string;
  subtitle?: string;
  children: ReactNode;
  onClose: () => void;
  wide?: boolean;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    const first = ref.current?.querySelector<HTMLElement>(
      "input, textarea, select, button",
    );
    first?.focus();
    function trap(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
      if (e.key === "Tab") {
        const items = Array.from(
          ref.current?.querySelectorAll<HTMLElement>(
            "button:not(:disabled), input:not(:disabled), textarea, select, a[href]",
          ) || [],
        );
        if (!items.length) return;
        const i = items.indexOf(document.activeElement as HTMLElement);
        if (e.shiftKey && i <= 0) {
          e.preventDefault();
          items.at(-1)?.focus();
        } else if (!e.shiftKey && i === items.length - 1) {
          e.preventDefault();
          items[0].focus();
        }
      }
    }
    window.addEventListener("keydown", trap);
    return () => {
      window.removeEventListener("keydown", trap);
      before?.focus();
    };
  }, [onClose]);
  return (
    <div
      className="modal-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={ref}
        className={`modal ${wide ? "modal-wide" : ""}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby="modal-title"
      >
        <header>
          <div>
            <h2 id="modal-title">{title}</h2>
            {subtitle && <p>{subtitle}</p>}
          </div>
          <button className="icon-button" aria-label="Cerrar" onClick={onClose}>
            <X size={18} />
          </button>
        </header>
        {children}
      </div>
    </div>
  );
}

export function Sparkline({
  samples,
  large = false,
}: {
  samples: Sample[];
  large?: boolean;
}) {
  const width = 800,
    height = large ? 180 : 105;
  const maximum = Math.max(...samples.map((s) => s.speed), 1);
  const points = samples
    .map(
      (s, i) =>
        `${(i / Math.max(samples.length - 1, 1)) * width},${height - 12 - (s.speed / maximum) * (height - 24)}`,
    )
    .join(" ");
  return (
    <div className={`speed-chart ${large ? "large" : ""}`}>
      <div className="chart-grid">
        <span>{bytes(maximum)}/s</span>
        <span>{bytes(maximum / 2)}/s</span>
        <span>0 B/s</span>
      </div>
      <svg
        viewBox={`0 0 ${width} ${height}`}
        preserveAspectRatio="none"
        role="img"
        aria-label="Velocidad real de transferencia durante esta sesión"
      >
        <defs>
          <linearGradient id="speed-gradient" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#007acc" stopOpacity=".27" />
            <stop offset="100%" stopColor="#007acc" stopOpacity="0" />
          </linearGradient>
        </defs>
        {[0.15, 0.5, 0.85].map((y) => (
          <line
            key={y}
            x1="0"
            x2={width}
            y1={height * y}
            y2={height * y}
            stroke="var(--border)"
            strokeDasharray="4 5"
          />
        ))}
        {samples.length > 1 && (
          <>
            <polygon
              points={`0,${height} ${points} ${width},${height}`}
              fill="url(#speed-gradient)"
            />
            <polyline
              points={points}
              fill="none"
              stroke="#168ed4"
              strokeWidth="2"
              vectorEffect="non-scaling-stroke"
            />
          </>
        )}
      </svg>
      <div className="chart-time">
        <span>Hace {Math.min(samples.length, 60)} s</span>
        <span>Ahora</span>
      </div>
    </div>
  );
}

export function Metric({
  title,
  value,
  unit,
  icon: Icon,
  trend,
  tone,
}: {
  title: string;
  value: string;
  unit: string;
  icon: LucideIcon;
  trend: string;
  tone: string;
}) {
  return (
    <section className={`metric-card ${tone}`}>
      <div>
        <span>{title}</span>
        <span className="metric-icon">
          <Icon size={17} />
        </span>
      </div>
      <h2>
        {value}
        <small>{unit}</small>
      </h2>
      <p>
        {tone === "green" ? (
          <span className="live-dot online" />
        ) : (
          <span className="metric-dash" />
        )}
        {trend}
      </p>
    </section>
  );
}

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
      {hint && <small>{hint}</small>}
    </label>
  );
}
