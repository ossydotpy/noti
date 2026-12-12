import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { getProject, updateProject } from "../api/client";
import { useAuth } from "../auth/AuthContext";
import { canConfigure, canSend } from "../capabilities";
import { Button, ErrorBanner, Field, MutedText, PageHeader, TextInput, errorMessage } from "../components/ui";
import { ActivityPanel } from "./ActivityPanel";
import { KeysPanel } from "./KeysPanel";
import { ProvidersPanel } from "./ProvidersPanel";
import { SendPanel } from "./SendPanel";
import { TemplatesPanel } from "./TemplatesPanel";
import { TopicsPanel } from "./TopicsPanel";

type Tab = "send" | "activity" | "providers" | "templates" | "topics" | "keys";

const allTabs: { id: Tab; label: string }[] = [
  { id: "send", label: "Send" },
  { id: "activity", label: "Activity" },
  { id: "providers", label: "Delivery services" },
  { id: "templates", label: "Messages" },
  { id: "topics", label: "Topics" },
  { id: "keys", label: "Sending keys" },
];

function isTab(value: string | null): value is Tab {
  return allTabs.some((entry) => entry.id === value);
}

export function ProjectDetailPage() {
  const params = useParams();
  const slug = params["slug"] ?? "";
  const decodedSlug = decodeURIComponent(slug);
  const { session } = useAuth();
  const sendAllowed = canSend(session?.scope);
  const configureAllowed = canConfigure(session?.scope);
  const [searchParams, setSearchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const project = useQuery({ queryKey: ["project", decodedSlug], queryFn: () => getProject(decodedSlug) });

  const requestedTab = searchParams.get("tab");
  const fallbackTab: Tab = sendAllowed ? "send" : "activity";
  const tab: Tab = isTab(requestedTab) && (requestedTab !== "send" || sendAllowed) ? requestedTab : fallbackTab;

  useEffect(() => {
    if (project.data) {
      setName(project.data.name);
    }
  }, [project.data]);

  function selectTab(next: Tab) {
    const params = new URLSearchParams(searchParams);
    params.set("tab", next);
    setSearchParams(params, { replace: true });
  }

  const rename = useMutation({
    mutationFn: () => updateProject(decodedSlug, name.trim()),
    onSuccess: async (updated) => {
      setName(updated.name);
      setError(null);
      await queryClient.invalidateQueries({ queryKey: ["project", decodedSlug] });
      await queryClient.invalidateQueries({ queryKey: ["projects"] });
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    rename.mutate();
  }

  if (project.isLoading) {
    return <MutedText>Loading project...</MutedText>;
  }
  if (project.error) {
    return <ErrorBanner message={errorMessage(project.error)} />;
  }
  const current = project.data;
  if (!current) {
    return <MutedText>We could not find that project.</MutedText>;
  }

  const tabs = allTabs.filter((entry) => entry.id !== "send" || sendAllowed);

  return (
    <div className="space-y-6">
      <ErrorBanner message={error} />
      <PageHeader
        title={current.name}
        caption={
          <>
            Short name <span className="font-mono text-[13px] text-foreground-secondary">{current.slug}</span>
          </>
        }
        actions={
          configureAllowed ? (
            <form onSubmit={handleSubmit} className="flex items-end gap-2">
              <Field label="Project name">
                <TextInput value={name} onChange={(event) => setName(event.target.value)} className="w-56" />
              </Field>
              <Button type="submit" variant="primary" disabled={rename.isPending || name.trim() === ""} className={name.trim() !== current.name ? "" : "invisible"}>
                Save name
              </Button>
            </form>
          ) : null
        }
      />
      <div className="no-scrollbar flex gap-1 overflow-x-auto border-b border-white/[0.14]">
        {tabs.map((entry) => (
          <button
            key={entry.id}
            type="button"
            onClick={() => selectTab(entry.id)}
            className={`relative -mb-px flex h-11 shrink-0 items-center whitespace-nowrap px-3 text-[14px] font-[600] transition-colors duration-[85ms] ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/35 ${
              tab === entry.id
                ? "text-foreground after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-foreground"
                : "text-faint hover:text-foreground"
            }`}
          >
            {entry.label}
          </button>
        ))}
      </div>
      {tab === "send" && sendAllowed ? <SendPanel slug={decodedSlug} projectName={current.name} canSend={sendAllowed} /> : null}
      {tab === "activity" ? <ActivityPanel slug={decodedSlug} canSend={sendAllowed} /> : null}
      {tab === "providers" ? <ProvidersPanel slug={decodedSlug} canConfigure={configureAllowed} /> : null}
      {tab === "templates" ? <TemplatesPanel slug={decodedSlug} projectName={current.name} canConfigure={configureAllowed} /> : null}
      {tab === "topics" ? <TopicsPanel slug={decodedSlug} canConfigure={configureAllowed} /> : null}
      {tab === "keys" ? <KeysPanel slug={decodedSlug} canConfigure={configureAllowed} /> : null}
    </div>
  );
}
