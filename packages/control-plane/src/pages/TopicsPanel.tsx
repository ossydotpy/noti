import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { createTopic, listTopics, updateTopic, type Topic } from "../api/client";
import { Button, Card, ErrorBanner, Field, MutedText, PanelTitle, SectionHeader, TextArea, TextInput, errorMessage } from "../components/ui";

function derivedSlug(name: string): string {
  let slug = "";
  let inSeparatorRun = false;
  for (const char of name.toLowerCase()) {
    if ((char >= "a" && char <= "z") || (char >= "0" && char <= "9")) {
      slug += char;
      inSeparatorRun = false;
    } else if (!inSeparatorRun) {
      slug += "-";
      inSeparatorRun = true;
    }
  }
  return slug.replace(/^-+|-+$/g, "");
}

export function TopicsPanel({ slug, canConfigure }: { slug: string; canConfigure: boolean }) {
  const queryClient = useQueryClient();
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [topicSlug, setTopicSlug] = useState("");
  const [description, setDescription] = useState("");
  const [editing, setEditing] = useState<Topic | null>(null);
  const [editName, setEditName] = useState("");
  const [editDescription, setEditDescription] = useState("");
  const [error, setError] = useState<string | null>(null);
  const topics = useQuery({ queryKey: ["topics", slug], queryFn: () => listTopics(slug) });

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: ["topics", slug] });
  };

  const create = useMutation({
    mutationFn: () =>
      createTopic(slug, {
        name: name.trim(),
        ...(topicSlug.trim() !== "" ? { slug: topicSlug.trim() } : {}),
        ...(description.trim() !== "" ? { description: description.trim() } : {}),
      }),
    onSuccess: async () => {
      setCreating(false);
      setName("");
      setTopicSlug("");
      setDescription("");
      setError(null);
      await invalidate();
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  const update = useMutation({
    mutationFn: (topic: Topic) =>
      updateTopic(slug, topic.slug, { name: editName.trim(), description: editDescription.trim() === "" ? null : editDescription.trim() }),
    onSuccess: async () => {
      setEditing(null);
      setError(null);
      await invalidate();
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    create.mutate();
  }

  function cancelCreate() {
    setCreating(false);
    setName("");
    setTopicSlug("");
    setDescription("");
    setError(null);
  }

  const showCreate = canConfigure && creating;
  const derived = derivedSlug(name);
  const effectiveSlug = topicSlug.trim() || derived;

  return (
    <div className="space-y-4">
      <SectionHeader
        title="Topics"
        caption="Topics let people choose which kinds of messages they want to receive."
        action={
          canConfigure && !showCreate ? (
            <Button
              variant="primary"
              onClick={() => {
                setCreating(true);
                setEditing(null);
                setError(null);
              }}
            >
              Add topic
            </Button>
          ) : undefined
        }
      />
      <ErrorBanner message={error} />
      {showCreate ? (
        <Card className="animate-in fade-in slide-in-from-bottom-1 p-5 duration-200 ease-out motion-reduce:animate-none">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <PanelTitle>Add a topic</PanelTitle>
            {effectiveSlug ? (
              <span className="rounded-chip bg-field px-2 py-0.5 font-mono text-caption text-muted-foreground ring-1 ring-line">{effectiveSlug}</span>
            ) : null}
          </div>
          <form onSubmit={handleSubmit} className="mt-4 space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Name">
                <TextInput value={name} onChange={(event) => setName(event.target.value)} required placeholder="Order updates" />
              </Field>
              <Field
                label="Short name (optional)"
                hint={
                  topicSlug.trim() || !derived ? (
                    "Leave empty and we will make one from the name."
                  ) : (
                    <>
                      Leave empty to use <span className="font-mono">{derived}</span>.
                    </>
                  )
                }
              >
                <TextInput value={topicSlug} onChange={(event) => setTopicSlug(event.target.value)} className="font-mono" />
              </Field>
            </div>
            <Field label="Description">
              <TextArea rows={3} value={description} onChange={(event) => setDescription(event.target.value)} placeholder="What is this topic about?" />
            </Field>
            <div className="flex flex-wrap gap-2 border-t border-line pt-4">
              <Button type="submit" variant="primary" disabled={create.isPending}>
                {create.isPending ? "Adding..." : "Add topic"}
              </Button>
              <Button type="button" onClick={cancelCreate}>
                Cancel
              </Button>
            </div>
          </form>
        </Card>
      ) : (
        <>
          {topics.isLoading ? <MutedText>Loading topics...</MutedText> : null}
          {topics.error ? <ErrorBanner message={errorMessage(topics.error)} /> : null}
          <Card className="divide-y divide-line">
            {(topics.data ?? []).map((topic) =>
              editing?.slug === topic.slug ? (
                <div key={topic.slug} className="px-4 py-3">
                  <form
                    onSubmit={(event) => {
                      event.preventDefault();
                      update.mutate(topic);
                    }}
                    className="space-y-3"
                  >
                    <div className="grid gap-4 sm:grid-cols-2">
                      <Field label="Name">
                        <TextInput value={editName} onChange={(event) => setEditName(event.target.value)} required />
                      </Field>
                      <Field label="Description">
                        <TextArea rows={3} value={editDescription} onChange={(event) => setEditDescription(event.target.value)} placeholder="What is this topic about?" />
                      </Field>
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <p className="text-caption text-faint">
                        Short name <span className="font-mono">{topic.slug}</span> cannot be changed later.
                      </p>
                      <div className="flex gap-2">
                        <Button type="submit" variant="primary" disabled={update.isPending}>
                          Save
                        </Button>
                        <Button type="button" onClick={() => setEditing(null)}>
                          Cancel
                        </Button>
                      </div>
                    </div>
                  </form>
                </div>
              ) : (
                <div key={topic.slug} className="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-body font-semibold text-foreground">{topic.name}</span>
                      <span className="rounded-chip bg-field px-2 py-0.5 font-mono text-caption text-muted-foreground ring-1 ring-line">{topic.slug}</span>
                    </div>
                    {topic.description ? <p className="mt-1 line-clamp-2 text-body text-muted-foreground">{topic.description}</p> : null}
                  </div>
                  {canConfigure ? (
                    <Button
                      onClick={() => {
                        setEditing(topic);
                        setEditName(topic.name);
                        setEditDescription(topic.description ?? "");
                      }}
                    >
                      Edit
                    </Button>
                  ) : null}
                </div>
              ),
            )}
            {topics.data !== undefined && topics.data.length === 0 ? <MutedText className="px-4 py-6 text-center">No topics yet.</MutedText> : null}
          </Card>
        </>
      )}
    </div>
  );
}
