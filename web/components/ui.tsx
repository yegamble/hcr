import { STATUS_LABEL } from "@/lib/format";

export type ButtonTone = "primary" | "secondary" | "danger";

// 44px minimum height keeps every control a comfortable touch target.
export function buttonClass(tone: ButtonTone = "primary") {
  const base =
    "inline-flex min-h-11 items-center justify-center gap-2 rounded-xl px-5 text-sm font-medium transition-colors disabled:opacity-50";
  if (tone === "secondary") return `${base} border border-line bg-surface text-ink hover:bg-sage`;
  if (tone === "danger") return `${base} border border-bad bg-surface text-bad`;
  return `${base} bg-accent text-accent-ink hover:bg-[#203b26]`;
}

export function Card({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return <section className={`rounded-card border border-line bg-surface p-6 ${className}`}>{children}</section>;
}

export function PageTitle({ title, lead }: { title: string; lead?: React.ReactNode }) {
  return (
    <header className="mb-8">
      <h1 className="font-serif text-4xl tracking-[-1px] sm:text-[44px]">{title}</h1>
      {lead && <p className="mt-4 max-w-2xl leading-relaxed text-muted">{lead}</p>}
    </header>
  );
}

const inputClass =
  "mt-2 block min-h-11 w-full rounded-xl border border-[#dedfd8] bg-surface px-3 py-2 text-sm text-ink placeholder:text-muted";

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="block text-sm font-medium">
      {label}
      {hint && <span className="mt-0.5 block font-normal text-muted">{hint}</span>}
      {children}
    </label>
  );
}

export function Input(props: React.InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} className={inputClass} />;
}

export function Select(props: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return <select {...props} className={inputClass} />;
}

export function Textarea(props: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea rows={4} {...props} className={inputClass} />;
}

type Tone = "good" | "warn" | "bad" | "neutral";

const toneClass: Record<Tone, string> = {
  good: "bg-good-soft text-good",
  warn: "bg-warn-soft text-warn",
  bad: "bg-bad-soft text-bad",
  neutral: "bg-field text-muted",
};

export function Badge({ children, tone = "neutral" }: { children: React.ReactNode; tone?: Tone }) {
  return (
    <span className={`inline-flex items-center rounded-full px-2.5 py-1 text-xs font-semibold ${toneClass[tone]}`}>
      {children}
    </span>
  );
}

const statusTone: Record<string, Tone> = {
  approved: "good",
  passed: "good",
  pending_review: "warn",
  pending: "warn",
  reserved: "warn",
  rejected: "bad",
  revoked: "bad",
  failed: "bad",
};

export function StatusBadge({ status }: { status: string }) {
  return <Badge tone={statusTone[status] ?? "neutral"}>{STATUS_LABEL[status] ?? status}</Badge>;
}

export function Notice({ children, tone = "good" }: { children: React.ReactNode; tone?: Tone }) {
  return (
    <p role="status" className={`mb-6 rounded-xl px-4 py-3 text-sm font-medium ${toneClass[tone]}`}>
      {children}
    </p>
  );
}

export function Loading() {
  return (
    <p role="status" className="py-16 text-center text-muted">
      Loading…
    </p>
  );
}
