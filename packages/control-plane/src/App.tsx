import { useQuery } from "@tanstack/react-query";
import { Bell, SignOut } from "@phosphor-icons/react";
import { useLayoutEffect, useRef, useState } from "react";
import { Link, Route, Routes, useLocation, useMatch } from "react-router-dom";
import { getInstanceHealth, getProject } from "./api/client";
import { useAuth } from "./auth/AuthContext";
import { accessLabel } from "./capabilities";
import { MessagePreview } from "./components/MessagePreview";
import { PreviewRailProvider, usePreviewRailState } from "./components/previewRail";
import { Button, DetailLink, MutedText, SectionHeader, StatRow } from "./components/ui";
import { InstanceHealthPage } from "./pages/InstanceHealth";
import { LoginPage } from "./pages/Login";
import { ProjectDetailPage } from "./pages/ProjectDetail";
import { ProjectsPage } from "./pages/Projects";

const sections = [
  { to: "/", label: "Projects" },
  { to: "/instance", label: "System status" },
];

function useHealth() {
  return useQuery({ queryKey: ["instance-health"], queryFn: getInstanceHealth });
}

function timeLeft(iso: string): string {
  const remaining = new Date(iso).getTime() - Date.now();
  if (!Number.isFinite(remaining)) {
    return "Unknown";
  }
  if (remaining <= 0) {
    return "Expired";
  }
  const minutes = Math.round(remaining / 60000);
  if (minutes < 60) {
    return `${minutes} min`;
  }
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest === 0 ? `${hours}h` : `${hours}h ${rest}m`;
}

function Brand() {
  return (
    <Link
      to="/"
      className="flex h-8 items-center gap-2 rounded-md px-1.5 text-[14px] font-[600] text-foreground transition-colors duration-[85ms] ease-out hover:bg-white/[0.04] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/40"
    >
      <span className="grid size-[18px] place-items-center rounded-[5px] bg-white/[0.08] shadow-[inset_0_0_0_0.5px_rgba(255,255,255,0.1)]">
        <Bell size={11} weight="fill" />
      </span>
      noti
    </Link>
  );
}

function InstanceStatus() {
  const health = useHealth();
  const ok = health.data?.doctor.ok ?? false;
  const state = health.isLoading
    ? { label: "Checking instance", dot: "bg-white/25" }
    : health.error || !health.data
      ? { label: "Instance unreachable", dot: "bg-[#f2797a]" }
      : ok
        ? { label: "All systems ok", dot: "bg-[#c8f56a]" }
        : { label: "Needs attention", dot: "bg-[#f5c451]" };
  return (
    <Link
      to="/instance"
      className="flex h-8 items-center gap-2 rounded-md px-2 text-[14px] font-[600] text-muted-foreground transition-colors duration-[85ms] ease-out hover:bg-white/[0.04] hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/40"
    >
      <span className={`size-[6px] rounded-full ${state.dot}`} />
      {state.label}
    </Link>
  );
}

function SectionNav() {
  const { logout } = useAuth();
  const location = useLocation();
  const listRef = useRef<HTMLDivElement | null>(null);
  const [indicator, setIndicator] = useState<{ x: number; width: number } | null>(null);

  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) {
      return;
    }
    const measure = () => {
      const active = list.querySelector<HTMLElement>('[aria-current="page"] [data-nav-label]');
      if (active) {
        setIndicator({ x: active.offsetLeft, width: active.offsetWidth });
      }
    };
    measure();
    if (typeof ResizeObserver === "undefined") {
      return;
    }
    const observer = new ResizeObserver(measure);
    observer.observe(list);
    void document.fonts?.ready.then(measure);
    return () => observer.disconnect();
  }, [location.pathname]);

  return (
    <div className="flex h-[49px] shrink-0 items-end gap-4 px-2 pr-4 max-md:pr-2">
      <div ref={listRef} className="no-scrollbar relative flex h-12 min-w-0 flex-1 items-center gap-0.5 overflow-x-auto px-[5px]">
        {sections.map((section) => {
          const isActive = section.to === "/" ? !location.pathname.startsWith("/instance") : location.pathname.startsWith(section.to);
          return (
            <Link
              key={section.to}
              to={section.to}
              aria-current={isActive ? "page" : undefined}
              className={`flex h-8 shrink-0 items-center rounded-md px-[11px] text-[14px] font-[600] transition-colors duration-[85ms] ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/40 ${
                isActive ? "text-foreground" : "text-faint hover:bg-white/[0.04] hover:text-foreground"
              }`}
            >
              <span data-nav-label>{section.label}</span>
            </Link>
          );
        })}
        <span
          aria-hidden
          className="absolute bottom-0 left-0 z-10 h-px bg-foreground transition-[transform,width,opacity] duration-[180ms] ease-[var(--ease-out)] motion-reduce:transition-none"
          style={{
            transform: `translateX(${indicator?.x ?? 0}px)`,
            width: indicator?.width ?? 0,
            opacity: indicator ? 1 : 0,
          }}
        />
      </div>
      <div className="flex shrink-0 items-center gap-1 pb-2.5">
        <Button
          variant="secondary"
          onClick={() => {
            void logout();
          }}
        >
          <SignOut size={14} />
          Log out
        </Button>
      </div>
    </div>
  );
}

function Chrome() {
  const { session } = useAuth();
  const match = useMatch("/projects/:slug");
  const slug = match?.params.slug ? decodeURIComponent(match.params.slug) : null;
  const project = useQuery({
    queryKey: ["project", slug ?? ""],
    queryFn: () => getProject(slug ?? ""),
    enabled: slug !== null,
  });
  const context = slug ? project.data?.name ?? slug : "control plane";
  return (
    <header className="flex h-11 shrink-0 items-center gap-1 px-2">
      <Brand />
      <span aria-hidden className="mx-1 h-3.5 w-px bg-white/[0.08]" />
      <span className="truncate text-[14px] text-muted-foreground">{context}</span>
      <div className="ml-auto flex items-center gap-1">
        <InstanceStatus />
        <span className="hidden px-1 text-[14px] text-faint sm:inline">{accessLabel(session?.scope)}</span>
      </div>
    </header>
  );
}

export function Rail() {
  const { session } = useAuth();
  const health = useHealth();
  const status = health.data?.status;
  const preview = usePreviewRailState();
  return (
    <aside className="hidden flex-col gap-10 xl:sticky xl:top-16 xl:flex xl:self-start">
      {preview ? (
        <MessagePreview message={preview.message} channel={preview.channel} />
      ) : (
      <>
      <section>
        <SectionHeader title="Instance" caption="This noti instance" action={<DetailLink to="/instance">Details</DetailLink>} />
        <dl className="mt-4">
          <StatRow
            label="Database"
            value={
              status ? (
                status.database.reachable ? (
                  <span className="inline-flex items-center gap-1.5">
                    <span className="size-[6px] rounded-full bg-[#c8f56a]" />
                    {status.database.latency_ms}ms
                  </span>
                ) : (
                  <span className="text-[#f2797a]">Not connected</span>
                )
              ) : (
                "-"
              )
            }
          />
          <StatRow label="Projects" value={status ? status.projects : "-"} />
          <StatRow label="Undelivered" value={status ? status.deliveries_failed : "-"} />
        </dl>
      </section>
      <section>
        <SectionHeader title="Session" caption={session ? `Signed in as ${session.name}` : "Signed out"} />
        <dl className="mt-4">
          <StatRow label="Access" value={accessLabel(session?.scope)} />
          <StatRow label="Key" value={<span className="font-mono text-[13px]">{session?.prefix ?? "-"}</span>} />
          <StatRow label="Expires" value={session?.expires_at ? timeLeft(session.expires_at) : "-"} />
        </dl>
        <MutedText className="mt-3 text-[13px] text-faint">Signing in again extends the session by two hours.</MutedText>
      </section>
      </>
      )}
    </aside>
  );
}

function Layout() {
  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-deep px-2 pb-2 text-foreground">
      <Chrome />
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-t-[10px] rounded-b-[14px] bg-background shadow-[var(--shadow-raised)]">
        <SectionNav />
        <main className="min-h-0 flex-1 overflow-y-auto [scrollbar-color:rgba(255,255,255,0.28)_transparent] [scrollbar-width:thin]">
          <div className="mx-auto w-[min(calc(100%_-_4rem),1432px)] pb-16 pt-16 max-md:w-[calc(100%_-_2rem)] max-md:pt-8">
            <PreviewRailProvider>
              <div className="grid gap-16 xl:grid-cols-[minmax(0,1fr)_352px]">
                <div className="min-w-0">
                  <Routes>
                    <Route path="/" element={<ProjectsPage />} />
                    <Route path="/projects/:slug" element={<ProjectDetailPage />} />
                    <Route path="/instance" element={<InstanceHealthPage />} />
                  </Routes>
                </div>
                <Rail />
              </div>
            </PreviewRailProvider>
          </div>
        </main>
      </div>
    </div>
  );
}

export function App() {
  const { session, loading } = useAuth();
  if (loading) {
    return (
      <div className="dark flex min-h-dvh items-center justify-center bg-deep text-sm text-muted-foreground">
        <p>Please wait...</p>
      </div>
    );
  }
  if (!session) {
    return (
      <Routes>
        <Route path="*" element={<LoginPage />} />
      </Routes>
    );
  }
  return <Layout />;
}
