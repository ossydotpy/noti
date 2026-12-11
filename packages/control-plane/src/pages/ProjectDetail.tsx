import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent } from "react";
import { useParams } from "react-router-dom";
import { getProject, updateProject } from "../api/client";
import { Button, ErrorBanner, Field, MutedText, PageHeader, TextInput, errorMessage } from "../components/ui";
import { KeysPanel } from "./KeysPanel";
import { ProvidersPanel } from "./ProvidersPanel";
import { TemplatesPanel } from "./TemplatesPanel";
import { TopicsPanel } from "./TopicsPanel";

type Tab = "providers" | "templates" | "topics" | "keys";

const tabs: { id: Tab; label: string }[] = [
  { id: "providers", label: "Delivery services" },
  { id: "templates", label: "Messages" },
  { id: "topics", label: "Topics" },
  { id: "keys", label: "Sending keys" },
];

export function ProjectDetailPage() {
  const params = useParams();
  const slug = params["slug"] ?? "";
  const decodedSlug = decodeURIComponent(slug);
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<Tab>("providers");
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const project = useQuery({ queryKey: ["project", decodedSlug], queryFn: () => getProject(decodedSlug) });

  useEffect(() => {
    if (project.data) {
      setName(project.data.name);
    }
  }, [project.data]);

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

  return (
    <div className="space-y-6">
      <ErrorBanner message={error} />
      <PageHeader
        title={current.name}
        caption={
          <>
            Short name <span className="font-mono text-xs text-foreground-secondary">{current.slug}</span>
          </>
        }
        actions={
          <form onSubmit={handleSubmit} className="flex items-end gap-2">
            <Field label="Project name">
              <TextInput value={name} onChange={(event) => setName(event.target.value)} className="w-56" />
            </Field>
            <Button type="submit" variant="primary" disabled={rename.isPending || name.trim() === ""} className={name.trim() !== current.name ? "" : "invisible"}>
              Save name
            </Button>
          </form>
        }
      />
      <div className="no-scrollbar flex gap-1 overflow-x-auto border-b border-white/[0.06]">
        {tabs.map((entry) => (
          <button
            key={entry.id}
            type="button"
            onClick={() => setTab(entry.id)}
            className={`relative -mb-px flex h-11 shrink-0 items-center whitespace-nowrap px-3 text-[13px] font-[530] transition-colors duration-[85ms] ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/20 ${
              tab === entry.id
                ? "text-foreground after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-foreground"
                : "text-faint hover:text-foreground"
            }`}
          >
            {entry.label}
          </button>
        ))}
      </div>
      {tab === "providers" ? <ProvidersPanel slug={decodedSlug} /> : null}
      {tab === "templates" ? <TemplatesPanel slug={decodedSlug} projectName={current.name} /> : null}
      {tab === "topics" ? <TopicsPanel slug={decodedSlug} /> : null}
      {tab === "keys" ? <KeysPanel slug={decodedSlug} /> : null}
    </div>
  );
}
