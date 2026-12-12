import { useEffect, useState, type ReactNode } from "react";
import { previewChannelOptions, previewChannelsFor, type PreviewChannel, type TemplateChannel } from "../templateChannel";

export interface PreviewMessage {
  appName: string;
  title: string;
  body: string;
  imageUrl: string;
}

function useMounted(): boolean {
  const [mounted, setMounted] = useState(false);
  useEffect(() => {
    setMounted(true);
  }, []);
  return mounted;
}

function ScreenFade({ children }: { children: ReactNode }) {
  const mounted = useMounted();
  return (
    <div className={`flex min-h-0 flex-1 flex-col transition-opacity duration-snap ease-out motion-reduce:transition-none ${mounted ? "opacity-100" : "opacity-0"}`}>
      {children}
    </div>
  );
}

function initialsOf(name: string): string {
  const characters = Array.from(name.trim());
  return characters.length === 0 ? "N" : characters.slice(0, 2).join("").toUpperCase();
}

function AppIcon({ name, className }: { name: string; className: string }) {
  return <div className={`flex shrink-0 items-center justify-center text-[11px] font-bold leading-none ${className}`}>{initialsOf(name)}</div>;
}

function ChannelSwitch({ active, onChange }: { active: PreviewChannel; onChange: (channel: PreviewChannel) => void }) {
  return (
    <div role="group" aria-label="Preview channel" className="flex w-fit items-center gap-0.5 rounded-md bg-white/[0.06] p-0.5 ring-1 ring-white/[0.16]">
      {previewChannelOptions.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-label={option.ariaLabel}
          aria-pressed={active === option.value}
          onClick={() => onChange(option.value)}
          className={`h-7 whitespace-nowrap rounded-chip px-3 text-caption font-semibold transition-[transform,translate,scale,background-color,color] duration-fast ease-out active:scale-[0.97] motion-reduce:active:scale-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus ${
            active === option.value ? "bg-fill-strong text-foreground" : "text-faint hover:text-foreground"
          }`}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

function StatusBar({ light }: { light: boolean }) {
  const tone = light ? "text-white" : "text-zinc-900";
  return (
    <div className={`absolute inset-x-0 top-0 z-30 flex items-center justify-between px-7 pt-3.5 text-[11px] font-semibold tracking-tight ${tone}`}>
      <span>9:41</span>
      <div className="flex items-center gap-1.5">
        <svg className="h-3 w-3.5" viewBox="0 0 18 12" fill="currentColor" aria-hidden>
          <rect x="0" y="8" width="3" height="4" rx="1" />
          <rect x="4.5" y="5.5" width="3" height="6.5" rx="1" />
          <rect x="9" y="3" width="3" height="9" rx="1" />
          <rect x="13.5" y="0" width="3" height="12" rx="1" />
        </svg>
        <svg className="h-3 w-3.5" viewBox="0 0 16 12" fill="currentColor" aria-hidden>
          <path d="M8 9.6a1.4 1.4 0 1 1 0 2.8 1.4 1.4 0 0 1 0-2.8Zm-3.6-2a5.2 5.2 0 0 1 7.2 0 .75.75 0 1 1-1.05 1.07 3.7 3.7 0 0 0-5.1 0A.75.75 0 0 1 4.4 7.6Zm-2.8-2.8a9.2 9.2 0 0 1 12.8 0 .75.75 0 1 1-1.05 1.07 7.7 7.7 0 0 0-10.7 0A.75.75 0 0 1 1.6 4.8Z" />
        </svg>
        <div className="flex items-center gap-0.5">
          <div className={`flex h-[11px] w-[20px] items-center rounded-[3px] border p-[1.5px] ${light ? "border-white/50" : "border-zinc-900/40"}`}>
            <div className={`h-full w-4/5 rounded-[1.5px] ${light ? "bg-white" : "bg-zinc-900"}`} />
          </div>
          <div className={`h-1 w-[1.5px] rounded-r-sm ${light ? "bg-white/50" : "bg-zinc-900/40"}`} />
        </div>
      </div>
    </div>
  );
}

function PushScreen({ message }: { message: PreviewMessage }) {
  const { appName, title, body, imageUrl } = message;
  const isPlaceholder = body.trim() === "";
  return (
    <div className="relative flex flex-1 flex-col justify-between overflow-hidden bg-[#101312] px-3.5 pb-6 pt-12 text-white">
      <div aria-hidden className="pointer-events-none absolute -top-16 left-1/2 h-64 w-64 -translate-x-1/2 rounded-full bg-[#c8f56a]/15 blur-3xl" />
      <div aria-hidden className="pointer-events-none absolute -bottom-10 right-0 h-56 w-56 rounded-full bg-[#8ec9f5]/10 blur-3xl" />
      <div className="relative z-10 flex flex-col items-center">
        <div className="text-xs font-medium text-white/70">Today</div>
        <div className="mt-0.5 text-[54px] font-semibold leading-none tracking-tight text-white/95">9:41</div>
        <div className="mt-7 w-full rounded-2xl border border-white/15 bg-white/15 p-3 shadow-[0_16px_40px_-16px_rgba(0,0,0,0.7)] backdrop-blur-xl">
          <div className="flex items-start gap-2.5">
            <AppIcon name={appName} className="h-9 w-9 rounded-lg bg-white/20 text-white" />
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-[11px] font-semibold uppercase tracking-wide text-white/75">{appName}</span>
                <span className="shrink-0 text-[10px] text-white/60">now</span>
              </div>
              {title.trim() === "" ? null : <p className="mt-0.5 text-[13px] font-semibold leading-snug text-white">{title}</p>}
              <p className={`mt-0.5 line-clamp-4 text-[12px] leading-snug ${isPlaceholder ? "italic text-white/50" : "text-white/85"}`}>
                {isPlaceholder ? "Your message text appears here." : body}
              </p>
            </div>
          </div>
          {imageUrl.trim() === "" ? null : <img src={imageUrl} alt="Notification image" className="mt-2.5 max-h-36 w-full rounded-xl object-cover" />}
        </div>
      </div>
      <div aria-hidden className="relative z-10 flex items-center justify-between px-4">
        <div className="flex h-10 w-10 items-center justify-center rounded-full bg-white/15 backdrop-blur-md">
          <svg className="h-4 w-4 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
            <path d="M18 6c0 2-2 2-2 4v10a2 2 0 0 1-2 2h-4a2 2 0 0 1-2-2V10c0-2-2-2-2-4V2h12z" />
            <path d="M6 6h12M12 12v2" />
          </svg>
        </div>
        <div className="flex h-10 w-10 items-center justify-center rounded-full bg-white/15 backdrop-blur-md">
          <svg className="h-4 w-4 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M3 9a2 2 0 0 1 2-2h2l1.5-2h7L17 7h2a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V9Z" />
            <circle cx="12" cy="13" r="3" />
          </svg>
        </div>
      </div>
    </div>
  );
}

function SmsScreen({ message }: { message: PreviewMessage }) {
  const { appName, body } = message;
  const isPlaceholder = body.trim() === "";
  return (
    <div className="flex flex-1 flex-col bg-white pt-9">
      <div className="flex flex-col items-center border-b border-zinc-200/80 bg-zinc-50/90 px-3 pb-2.5 pt-3">
        <div className="flex w-full items-center justify-between">
          <span className="text-[#0a84ff]">
            <svg className="h-5 w-5" viewBox="0 0 20 20" fill="currentColor" aria-hidden>
              <path fillRule="evenodd" d="M12.79 5.23a.75.75 0 0 1-.02 1.06L8.832 10l3.938 3.71a.75.75 0 1 1-1.04 1.08l-4.5-4.25a.75.75 0 0 1 0-1.08l4.5-4.25a.75.75 0 0 1 1.06.02Z" clipRule="evenodd" />
            </svg>
          </span>
          <div className="flex min-w-0 flex-col items-center">
            <AppIcon name={appName} className="h-9 w-9 rounded-full bg-zinc-300 text-zinc-700" />
            <span className="mt-1 flex max-w-[180px] items-center gap-0.5 text-[11px] font-medium text-zinc-900">
              <span className="truncate">{appName}</span>
              <svg className="h-3 w-3 shrink-0 text-zinc-400" viewBox="0 0 20 20" fill="currentColor" aria-hidden>
                <path fillRule="evenodd" d="M7.21 14.77a.75.75 0 0 1 .02-1.06L11.168 10 7.23 6.29a.75.75 0 1 1 1.04-1.08l4.5 4.25a.75.75 0 0 1 0 1.08l-4.5 4.25a.75.75 0 0 1-1.06-.02Z" clipRule="evenodd" />
              </svg>
            </span>
          </div>
          <span className="w-5" />
        </div>
      </div>
      <div className="flex-1 space-y-3 overflow-y-auto px-3.5 py-4">
        <div className="text-center text-[10px] font-medium text-zinc-400">
          Text Message • SMS
          <div className="mt-0.5">Today 9:41 AM</div>
        </div>
        <div className="flex flex-col items-start">
          <div className="max-w-[85%] rounded-2xl rounded-bl-sm bg-[#e9e9eb] px-3.5 py-2.5 text-[13px] leading-snug text-zinc-900">
            <p className={`whitespace-pre-wrap break-words ${isPlaceholder ? "italic text-zinc-400" : ""}`}>{isPlaceholder ? "Your message text appears here." : body}</p>
          </div>
        </div>
      </div>
      <div aria-hidden className="flex items-center gap-2 border-t border-zinc-100 bg-white px-3 pb-7 pt-2">
        <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-zinc-200 text-zinc-500">
          <svg className="h-4 w-4" viewBox="0 0 20 20" fill="currentColor">
            <path d="M10.75 4.75a.75.75 0 0 0-1.5 0v4.5h-4.5a.75.75 0 0 0 0 1.5h4.5v4.5a.75.75 0 0 0 1.5 0v-4.5h4.5a.75.75 0 0 0 0-1.5h-4.5v-4.5Z" />
          </svg>
        </div>
        <div className="flex flex-1 items-center justify-between rounded-full border border-zinc-300 px-3 py-1 text-[12px] text-zinc-400">
          <span>Text Message</span>
          <div className="flex h-5 w-5 items-center justify-center rounded-full bg-green-500 text-white">
            <svg className="h-3 w-3" viewBox="0 0 20 20" fill="currentColor">
              <path fillRule="evenodd" d="M10 17a.75.75 0 0 1-.75-.75V5.612L5.29 9.77a.75.75 0 0 1-1.08-1.04l5.25-5.5a.75.75 0 0 1 1.08 0l5.25 5.5a.75.75 0 1 1-1.08 1.04l-3.96-4.158V16.25A.75.75 0 0 1 10 17Z" clipRule="evenodd" />
            </svg>
          </div>
        </div>
      </div>
    </div>
  );
}

function InAppScreen({ message }: { message: PreviewMessage }) {
  const { appName, title, body, imageUrl } = message;
  const isPlaceholder = body.trim() === "";
  return (
    <div className="flex flex-1 flex-col bg-zinc-50">
      <div className="px-4 pb-1 pt-10">
        <div className="text-[17px] font-bold text-zinc-900">Notifications</div>
        <div className="text-[11px] font-medium text-zinc-400">Your inbox</div>
      </div>
      <div className="space-y-2.5 px-3.5 py-3">
        <div className="rounded-2xl bg-white p-3 shadow-sm ring-1 ring-zinc-200/80">
          <div className="flex items-start gap-2.5">
            <AppIcon name={appName} className="h-8 w-8 shrink-0 rounded-lg bg-zinc-900 text-white" />
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-[11px] font-semibold tracking-wide text-zinc-500 uppercase">{appName}</span>
                <span className="shrink-0 text-[10px] text-zinc-400">now</span>
              </div>
              {title.trim() === "" ? null : <p className="mt-1 text-[13px] font-semibold leading-snug text-zinc-900">{title}</p>}
              <p className={`mt-0.5 line-clamp-4 text-[12px] leading-snug ${isPlaceholder ? "italic text-zinc-400" : "text-zinc-600"}`}>
                {isPlaceholder ? "Your message text appears here." : body}
              </p>
            </div>
          </div>
          {imageUrl.trim() === "" ? null : <img src={imageUrl} alt="Notification image" className="mt-2.5 max-h-36 w-full rounded-xl object-cover" />}
        </div>
        <div aria-hidden className="rounded-2xl bg-white/70 p-3 ring-1 ring-zinc-200/60">
          <div className="h-2.5 w-24 rounded-full bg-zinc-200" />
          <div className="mt-2 h-2.5 w-40 rounded-full bg-zinc-200" />
          <div className="mt-2 h-2.5 w-28 rounded-full bg-zinc-200" />
        </div>
      </div>
    </div>
  );
}

export function MessagePreview({ message, channel }: { message: PreviewMessage; channel: TemplateChannel }) {
  const available = previewChannelsFor(channel);
  const [selected, setSelected] = useState<PreviewChannel>("push");
  const active = available.includes(selected) ? selected : available[0];
  const mounted = useMounted();

  return (
    <div className={`mx-auto w-full max-w-[320px] select-none transition-[opacity,transform,translate,scale] duration-200 ease-out motion-reduce:transition-none ${mounted ? "opacity-100 scale-100" : "opacity-0 scale-[0.97]"}`}>
      {available.length > 1 ? (
        <div className="mb-3 flex justify-center">
          <ChannelSwitch active={active} onChange={setSelected} />
        </div>
      ) : null}
      <div className="relative">
        <div aria-hidden className="absolute -left-[3px] top-[100px] h-7 w-[3px] rounded-l-sm bg-zinc-700" />
        <div aria-hidden className="absolute -left-[3px] top-[142px] h-12 w-[3px] rounded-l-sm bg-zinc-700" />
        <div aria-hidden className="absolute -left-[3px] top-[200px] h-12 w-[3px] rounded-l-sm bg-zinc-700" />
        <div aria-hidden className="absolute -right-[3px] top-[160px] h-16 w-[3px] rounded-r-sm bg-zinc-700" />
        <div className="relative h-[650px] w-full rounded-[50px] border-[4px] border-zinc-800 bg-zinc-950 p-[10px] shadow-[0_25px_60px_-15px_rgba(0,0,0,0.6)] ring-1 ring-white/10">
          <div className={`relative flex h-full w-full flex-col overflow-hidden rounded-[40px] ${active === "push" ? "bg-[#101312]" : "bg-zinc-50"}`}>
            <div aria-hidden className="pointer-events-none absolute left-1/2 top-2.5 z-40 flex h-[26px] w-[96px] -translate-x-1/2 items-center justify-end rounded-full bg-black px-2.5">
              <div className="h-2.5 w-2.5 rounded-full bg-zinc-900 ring-1 ring-zinc-800" />
            </div>
            <StatusBar light={active === "push"} />
            <ScreenFade key={active}>
              {active === "push" ? <PushScreen message={message} /> : active === "in_app" ? <InAppScreen message={message} /> : <SmsScreen message={message} />}
            </ScreenFade>
            <div aria-hidden className={`pointer-events-none absolute bottom-2 left-1/2 z-40 h-1 w-28 -translate-x-1/2 rounded-full ${active === "push" ? "bg-white/80" : "bg-zinc-900/80"}`} />
          </div>
        </div>
      </div>
    </div>
  );
}
