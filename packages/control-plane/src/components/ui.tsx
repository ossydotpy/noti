import * as AlertDialog from "@radix-ui/react-alert-dialog";
import { CaretRight } from "@phosphor-icons/react";
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes, TextareaHTMLAttributes } from "react";
import { Link } from "react-router-dom";
import { ApiError } from "../api/client";

const inputClass =
  "h-9 w-full rounded-md border border-line-strong bg-field px-2.5 text-body text-foreground placeholder:text-faint transition-colors duration-fast ease-out hover:border-focus focus:border-focus focus:bg-field-hover focus:outline-none focus:ring-2 focus:ring-focus disabled:cursor-not-allowed";

export function PageHeader({ title, caption, meta, actions }: { title: ReactNode; caption?: ReactNode; meta?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        <div className="flex items-center gap-3">
          <PageTitle>{title}</PageTitle>
          {meta}
        </div>
        {caption ? <MutedText className="mt-1.5">{caption}</MutedText> : null}
      </div>
      {actions ? <div className="flex flex-wrap items-center gap-2 max-sm:w-full">{actions}</div> : null}
    </div>
  );
}

export function SectionHeader({ title, caption, action }: { title: ReactNode; caption?: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-4">
      <div className="min-w-0">
        <h2 className="text-title font-semibold text-foreground">{title}</h2>
        {caption ? <p className="mt-1 text-body text-muted-foreground">{caption}</p> : null}
      </div>
      {action ? <div className="shrink-0">{action}</div> : null}
    </div>
  );
}

export function PageTitle({ children }: { children: ReactNode }) {
  return <h1 className="text-display font-semibold tracking-tighten text-foreground">{children}</h1>;
}

export function PanelTitle({ children }: { children: ReactNode }) {
  return <h2 className="text-title font-semibold text-foreground">{children}</h2>;
}

export function MutedText({ children, className }: { children: ReactNode; className?: string }) {
  return <p className={`text-body text-muted-foreground ${className ?? ""}`}>{children}</p>;
}

export function DetailLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link
      to={to}
      className="inline-flex h-8 items-center gap-1.5 rounded-md bg-fill px-3 text-body font-semibold text-foreground shadow-lift ring-1 ring-line transition-[background-color,transform] duration-fast ease-out hover:bg-fill-strong active:scale-[0.97] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
    >
      {children}
      <CaretRight size={14} weight="bold" className="text-muted-foreground" />
    </Link>
  );
}

export function StatRow({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-line py-2 last:border-b-0 max-sm:flex-col max-sm:items-start max-sm:gap-0.5">
      <dt className="text-body text-muted-foreground">{label}</dt>
      <dd className="text-body font-semibold text-foreground tabular-nums max-sm:text-left">{value}</dd>
    </div>
  );
}

export function Field({ label, hint, children }: { label: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <div>
      <label className="block">
        <span className="mb-2 block text-caption font-semibold text-muted-foreground">{label}</span>
        {children}
      </label>
      {hint ? <p className="mt-1.5 text-caption text-faint">{hint}</p> : null}
    </div>
  );
}

export function TextInput(props: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} className={`${inputClass} ${props.className ?? ""}`} />;
}

export function NumberInput(props: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} type="number" className={`${inputClass} ${props.className ?? ""}`} />;
}

export function TextArea(props: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea {...props} className={`${inputClass} h-auto py-2 font-mono text-body leading-6 ${props.className ?? ""}`} />;
}

export function Select(props: SelectHTMLAttributes<HTMLSelectElement>) {
  return <select {...props} className={`${inputClass} ${props.className ?? ""}`} />;
}

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary" | "danger" | "ghost";
}

export function Button({ variant = "secondary", ...props }: ButtonProps) {
  const styles = {
    primary:
      "h-9 bg-foreground px-3.5 text-body font-semibold text-background hover:bg-foreground/90 active:scale-[0.97] disabled:bg-fill disabled:text-faint disabled:hover:bg-fill",
    secondary:
      "h-8 bg-fill px-3 text-body font-semibold text-foreground shadow-lift ring-1 ring-line hover:bg-fill-strong active:scale-[0.97] disabled:bg-transparent disabled:text-faint disabled:shadow-none disabled:ring-line disabled:hover:bg-transparent",
    danger:
      "h-8 bg-danger-surface px-3 text-body font-semibold text-danger ring-1 ring-danger-border hover:bg-danger-surface-hover active:scale-[0.97] disabled:bg-transparent disabled:text-danger/70 disabled:ring-danger-surface disabled:hover:bg-transparent",
    ghost:
      "h-8 px-2 text-body font-semibold text-muted-foreground hover:bg-fill hover:text-foreground active:scale-[0.97] disabled:text-faint disabled:hover:bg-transparent",
  } as const;
  return (
    <button
      {...props}
      className={`inline-flex shrink-0 items-center justify-center gap-1.5 rounded-md leading-none transition-[background-color,color,box-shadow,transform] duration-fast ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus disabled:pointer-events-none ${styles[variant]} ${props.className ?? ""}`}
    />
  );
}

export function Card({ children, className }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-md border border-line bg-card ${className ?? ""}`}>{children}</section>;
}

export function Badge({ tone = "neutral", children }: { tone?: "neutral" | "green" | "red" | "amber"; children: ReactNode }) {
  const tones = {
    neutral: "bg-fill text-muted-foreground ring-1 ring-inset ring-line",
    green: "bg-success-surface text-success ring-1 ring-inset ring-success-border",
    red: "bg-danger-surface text-danger ring-1 ring-inset ring-danger-border",
    amber: "bg-warning-surface text-warning ring-1 ring-inset ring-warning-border",
  } as const;
  return (
    <span className={`inline-flex h-5 items-center rounded-badge px-2 text-badge font-semibold leading-none ${tones[tone]}`}>
      {children}
    </span>
  );
}

export function ErrorBanner({ message }: { message: string | null }) {
  if (!message) {
    return null;
  }
  return (
    <div role="alert" className="rounded-md bg-danger-surface px-3 py-2 text-body text-danger ring-1 ring-danger-border">
      {message}
    </div>
  );
}

export function WarningBanner({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-md bg-warning-surface px-3 py-2 text-body text-warning ring-1 ring-warning-border">
      {children}
    </div>
  );
}

export function ChoiceCard({
  checked,
  disabled = false,
  label,
  caption,
  control,
}: {
  checked: boolean;
  disabled?: boolean;
  label: ReactNode;
  caption?: ReactNode;
  control: ReactNode;
}) {
  return (
    <label
      className={`flex items-start gap-2.5 rounded-md border p-3 transition-colors duration-fast ease-out has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus ${
        checked ? "border-line-strong bg-fill" : "border-line bg-field"
      } ${disabled ? "opacity-75" : "cursor-pointer hover:border-line"}`}
    >
      {control}
      <span className="min-w-0">
        <span className="block text-body font-semibold text-foreground">{label}</span>
        {caption ? <span className="mt-0.5 block text-caption text-faint">{caption}</span> : null}
      </span>
    </label>
  );
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  onConfirm,
  onOpenChange,
}: {
  open: boolean;
  title: string;
  description: string;
  confirmLabel: string;
  onConfirm: () => void;
  onOpenChange: (open: boolean) => void;
}) {
  return (
    <AlertDialog.Root open={open} onOpenChange={onOpenChange}>
      <AlertDialog.Portal>
        <AlertDialog.Overlay className="fixed inset-0 bg-overlay backdrop-blur-xs duration-200 ease-out data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0 motion-reduce:animate-none" />
        <AlertDialog.Content className="fixed inset-x-4 top-1/2 mx-auto max-w-md -translate-y-1/2 rounded-lg border border-line-strong bg-card p-6 shadow-dialog duration-200 ease-out data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95 motion-reduce:animate-none">
          <AlertDialog.Title className="text-title font-semibold text-foreground">{title}</AlertDialog.Title>
          <AlertDialog.Description className="mt-2 text-body text-muted-foreground">{description}</AlertDialog.Description>
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialog.Cancel asChild>
              <Button type="button">Cancel</Button>
            </AlertDialog.Cancel>
            <AlertDialog.Action asChild>
              <Button type="button" variant="danger" onClick={onConfirm}>
                {confirmLabel}
              </Button>
            </AlertDialog.Action>
          </div>
        </AlertDialog.Content>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}

export function formatDateTime(value: string | null | undefined): string {
  if (!value) {
    return "-";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString();
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const fields = Object.entries(error.fields);
    if (fields.length > 0) {
      return `${error.message}: ${fields.map(([field, message]) => `${field}: ${message}`).join("; ")}`;
    }
  }
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}
