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
      className="flex h-8 items-center gap-2 rounded-md px-1.5 text-body font-semibold text-foreground transition-colors duration-fast ease-out hover:bg-fill-subtle focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
    >
      <span className="grid size-4.5 place-items-center rounded-chip bg-fill ring-1 ring-inset ring-line">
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
    ? { label: "Checking instance", dot: "bg-foreground/25" }
    : health.error || !health.data
      ? { label: "Instance unreachable", dot: "bg-danger" }
      : ok
        ? { label: "All systems ok", dot: "bg-success" }
        : { label: "Needs attention", dot: "bg-warning" };
  return (
    <Link
      to="/instance"
      className="flex h-8 items-center gap-2 rounded-md px-2 text-body font-semibold text-muted-foreground transition-colors duration-fast ease-out hover:bg-fill-subtle hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
    >
      <span className={`size-1.5 rounded-full ${state.dot}`} />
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
    <div className="flex h-12 shrink-0 items-end gap-4 px-2 pr-4 max-md:pr-2">
      <div ref={listRef} className="no-scrollbar relative flex h-12 min-w-0 flex-1 items-center gap-0.5 overflow-x-auto px-1.25">
        {sections.map((section) => {
          const isActive = section.to === "/" ? !location.pathname.startsWith("/instance") : location.pathname.startsWith(section.to);
          return (
            <Link
              key={section.to}
              to={section.to}
              aria-current={isActive ? "page" : undefined}
              className={`flex h-8 shrink-0 items-center rounded-md px-2.75 text-body font-semibold transition-colors duration-fast ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus ${
                isActive ? "text-foreground" : "text-faint hover:bg-fill-subtle hover:text-foreground"
              }`}
            >
              <span data-nav-label>{section.label}</span>
            </Link>
          );
        })}
        <span
          aria-hidden
          className="absolute bottom-0 left-0 z-10 h-px bg-foreground transition-[transform,width,opacity] duration-200 ease-out motion-reduce:transition-none"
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
      <span aria-hidden className="mx-1 h-3.5 w-px bg-fill" />
      <span className="truncate text-body text-muted-foreground">{context}</span>
      <div className="ml-auto flex items-center gap-1">
        <InstanceStatus />
        <span className="hidden px-1 text-body text-faint sm:inline">{accessLabel(session?.scope)}</span>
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
                    <span className="size-1.5 rounded-full bg-success" />
                    {status.database.latency_ms}ms
                  </span>
                ) : (
                  <span className="text-danger">Not connected</span>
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
          <StatRow label="Key" value={<span className="font-mono text-caption">{session?.prefix ?? "-"}</span>} />
          <StatRow label="Expires" value={session?.expires_at ? timeLeft(session.expires_at) : "-"} />
        </dl>
        <MutedText className="mt-3 text-caption text-faint">Signing in again extends the session by two hours.</MutedText>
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
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-t-panel rounded-b-panel-lg bg-background shadow-raised">
        <SectionNav />
        <main className="min-h-0 flex-1 overflow-y-auto scrollbar-thin">
          <div className="mx-auto w-full max-w-shell pb-16 pt-16 max-md:max-w-shell-sm max-md:pt-8">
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
