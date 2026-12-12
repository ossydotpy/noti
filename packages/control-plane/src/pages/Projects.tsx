import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CaretRight } from "@phosphor-icons/react";
import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { createProject, listProjects } from "../api/client";
import { useAuth } from "../auth/AuthContext";
import { canConfigure } from "../capabilities";
import { Button, Card, PanelTitle, ErrorBanner, Field, MutedText, PageHeader, TextInput, errorMessage } from "../components/ui";

export function ProjectsPage() {
  const queryClient = useQueryClient();
  const { session } = useAuth();
  const configureAllowed = canConfigure(session?.scope);
  const [creating, setCreating] = useState(false);
  const [slug, setSlug] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const projects = useQuery({ queryKey: ["projects"], queryFn: listProjects });

  function closeForm() {
    setCreating(false);
    setSlug("");
    setName("");
    setError(null);
  }

  const create = useMutation({
    mutationFn: () => createProject(slug.trim(), name.trim()),
    onSuccess: async () => {
      closeForm();
      await queryClient.invalidateQueries({ queryKey: ["projects"] });
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    create.mutate();
  }

  return (
    <div className="space-y-8">
      <PageHeader
        title="Projects"
        caption="Each project is one app. Open a project to control how it sends messages."
        actions={
          !configureAllowed || creating ? null : (
            <Button
              variant="primary"
              className="max-sm:w-full"
              onClick={() => {
                setCreating(true);
                setError(null);
              }}
            >
              New project
            </Button>
          )
        }
      />
      {configureAllowed && creating ? (
        <Card className="p-4">
          <PanelTitle>New project</PanelTitle>
          <form
            onSubmit={handleSubmit}
            onKeyDown={(event) => {
              if (event.key === "Escape") {
                closeForm();
              }
            }}
            className="mt-4 space-y-4"
          >
            <ErrorBanner message={error} />
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Short name (no spaces)">
                <TextInput
                  autoFocus
                  placeholder="my-app"
                  value={slug}
                  onChange={(event) => setSlug(event.target.value)}
                  required
                />
              </Field>
              <Field label="Name">
                <TextInput placeholder="My App" value={name} onChange={(event) => setName(event.target.value)} required />
              </Field>
            </div>
            <div className="flex gap-2">
              <Button type="submit" variant="primary" disabled={create.isPending}>
                {create.isPending ? "Adding..." : "Add project"}
              </Button>
              <Button type="button" onClick={closeForm}>
                Cancel
              </Button>
            </div>
          </form>
        </Card>
      ) : null}
      {projects.error ? <ErrorBanner message={errorMessage(projects.error)} /> : null}
      <Card>
        {projects.isLoading ? (
          <MutedText className="px-4 py-6">Loading projects...</MutedText>
        ) : (projects.data ?? []).length === 0 ? (
          <MutedText className="px-4 py-6">
            {creating ? "Fill in the form above to add your first project." : configureAllowed ? "No projects yet. Use New project to add your first one." : "No projects yet."}
          </MutedText>
        ) : (
          <ul className="divide-y divide-white/[0.14]">
            {(projects.data ?? []).map((project) => (
              <li key={project.id}>
                <Link
                  to={`/projects/${encodeURIComponent(project.slug)}`}
                  className="group flex items-center justify-between gap-4 px-4 py-3 transition-colors duration-[85ms] ease-out hover:bg-white/[0.03] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-white/35"
                >
                  <span className="min-w-0">
                    <span className="block truncate text-[14px] font-[600] leading-5 text-foreground">{project.name}</span>
                    <span className="block truncate font-mono text-[13px] leading-5 text-faint">{project.slug}</span>
                  </span>
                  <CaretRight
                    size={14}
                    weight="bold"
                    className="shrink-0 text-faint transition-[color,transform] duration-[85ms] ease-out group-hover:translate-x-px group-hover:text-muted-foreground"
                  />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
