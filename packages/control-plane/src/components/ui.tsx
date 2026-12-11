import * as AlertDialog from "@radix-ui/react-alert-dialog";
import { CaretRight } from "@phosphor-icons/react";
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes, TextareaHTMLAttributes } from "react";
import { Link } from "react-router-dom";
import { ApiError } from "../api/client";

const inputClass =
  "h-9 w-full rounded-md border border-input bg-[#1b1b1b] px-2.5 text-[13px] text-foreground placeholder:text-faint transition-colors duration-[85ms] ease-out hover:border-white/20 focus:border-white/25 focus:bg-[#1e1e1e] focus:outline-none focus:ring-2 focus:ring-white/10 disabled:cursor-not-allowed disabled:opacity-50";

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
        <h2 className="text-[15px] font-[530] leading-5 text-foreground">{title}</h2>
        {caption ? <p className="mt-1 text-[13px] leading-5 text-muted-foreground">{caption}</p> : null}
      </div>
      {action ? <div className="shrink-0">{action}</div> : null}
    </div>
  );
}

export function PageTitle({ children }: { children: ReactNode }) {
  return <h1 className="text-[21px] font-[530] leading-6 tracking-[-0.01em] text-foreground">{children}</h1>;
}

export function PanelTitle({ children }: { children: ReactNode }) {
  return <h2 className="text-[15px] font-[530] leading-5 text-foreground">{children}</h2>;
}

export function MutedText({ children, className }: { children: ReactNode; className?: string }) {
  return <p className={`text-[13px] leading-5 text-muted-foreground ${className ?? ""}`}>{children}</p>;
}

export function DetailLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link
      to={to}
      className="inline-flex h-7 items-center gap-1.5 rounded-md bg-white/[0.06] px-3 text-[13px] font-[530] text-foreground shadow-[inset_0_1px_0_rgba(255,255,255,0.06),0_1px_2px_rgba(0,0,0,0.4)] ring-1 ring-white/[0.14] transition-[background-color,transform] duration-[85ms] ease-out hover:bg-white/[0.09] active:scale-[0.97] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/25"
    >
      {children}
      <CaretRight size={13} weight="bold" className="text-muted-foreground" />
    </Link>
  );
}

export function StatRow({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-white/[0.06] py-2 last:border-b-0 max-sm:flex-col max-sm:items-start max-sm:gap-0.5">
      <dt className="text-[13px] leading-5 text-muted-foreground">{label}</dt>
      <dd className="text-[13px] font-[530] leading-5 text-foreground tabular-nums max-sm:text-left">{value}</dd>
    </div>
  );
}

export function Field({ label, hint, children }: { label: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <div>
      <label className="block">
        <span className="mb-2 block text-[12px] font-[530] leading-4 text-muted-foreground">{label}</span>
        {children}
      </label>
      {hint ? <p className="mt-1.5 text-[12px] leading-[18px] text-faint">{hint}</p> : null}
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
  return <textarea {...props} className={`${inputClass} h-auto py-2 font-mono text-xs leading-5 ${props.className ?? ""}`} />;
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
      "h-8 bg-foreground px-3.5 text-[13px] font-[530] text-background hover:bg-white/90 active:scale-[0.97] disabled:bg-white/[0.06] disabled:text-faint disabled:hover:bg-white/[0.06]",
    secondary:
      "h-7 bg-white/[0.06] px-3 text-[13px] font-[530] text-foreground shadow-[inset_0_1px_0_rgba(255,255,255,0.06),0_1px_2px_rgba(0,0,0,0.4)] ring-1 ring-white/[0.14] hover:bg-white/[0.09] active:scale-[0.97] disabled:bg-transparent disabled:text-faint disabled:shadow-none disabled:ring-white/[0.06] disabled:hover:bg-transparent",
    danger:
      "h-7 bg-[#f2797a]/10 px-3 text-[13px] font-[530] text-[#f2797a] ring-1 ring-[#f2797a]/25 hover:bg-[#f2797a]/15 active:scale-[0.97] disabled:bg-transparent disabled:text-[#f2797a]/40 disabled:ring-[#f2797a]/10 disabled:hover:bg-transparent",
    ghost:
      "h-7 px-2 text-[13px] font-[530] text-muted-foreground hover:bg-white/[0.06] hover:text-foreground active:scale-[0.97] disabled:text-faint/50 disabled:hover:bg-transparent",
  } as const;
  return (
    <button
      {...props}
      className={`inline-flex shrink-0 items-center justify-center gap-1.5 rounded-md leading-none transition-[background-color,color,box-shadow,transform] duration-[85ms] ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/25 disabled:pointer-events-none ${styles[variant]} ${props.className ?? ""}`}
    />
  );
}

export function Card({ children, className }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-md border border-border bg-card ${className ?? ""}`}>{children}</section>;
}

export function Badge({ tone = "neutral", children }: { tone?: "neutral" | "green" | "red" | "amber"; children: ReactNode }) {
  const tones = {
    neutral: "bg-white/[0.07] text-muted-foreground shadow-[inset_0_0_0_0.5px_rgba(255,255,255,0.08)]",
    green: "bg-[#c8f56a]/10 text-[#c8f56a] shadow-[inset_0_0_0_0.5px_rgba(200,245,106,0.22)]",
    red: "bg-[#f2797a]/10 text-[#f2797a] shadow-[inset_0_0_0_0.5px_rgba(242,121,122,0.22)]",
    amber: "bg-[#f5c451]/10 text-[#f5c451] shadow-[inset_0_0_0_0.5px_rgba(245,196,81,0.22)]",
  } as const;
  return (
    <span className={`inline-flex h-[18px] items-center rounded-[3px] px-1.5 text-[11px] font-[530] leading-none ${tones[tone]}`}>
      {children}
    </span>
  );
}

export function ErrorBanner({ message }: { message: string | null }) {
  if (!message) {
    return null;
  }
  return (
    <div role="alert" className="rounded-md bg-[#f2797a]/10 px-3 py-2 text-[13px] leading-5 text-[#f2797a] ring-1 ring-[#f2797a]/25">
      {message}
    </div>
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
        <AlertDialog.Overlay className="fixed inset-0 bg-black/60 backdrop-blur-[2px]" />
        <AlertDialog.Content className="fixed inset-x-4 top-1/2 mx-auto max-w-md -translate-y-1/2 rounded-lg border border-white/10 bg-[#242424] p-6 shadow-[0_24px_64px_-16px_rgba(0,0,0,0.8)]">
          <AlertDialog.Title className="text-[15px] font-[530] leading-5 text-foreground">{title}</AlertDialog.Title>
          <AlertDialog.Description className="mt-2 text-[13px] leading-5 text-muted-foreground">{description}</AlertDialog.Description>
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
