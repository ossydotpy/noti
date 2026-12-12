import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { createTopic, listTopics, updateTopic, type Topic } from "../api/client";
import { Button, Card, PanelTitle, ErrorBanner, errorMessage, Field, MutedText, TextInput } from "../components/ui";

export function TopicsPanel({ slug, canConfigure }: { slug: string; canConfigure: boolean }) {
  const queryClient = useQueryClient();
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

  return (
    <div className="space-y-4">
      <div>
        <PanelTitle>Topics</PanelTitle>
        <MutedText className="mt-1">Topics let people choose which kinds of messages they want to receive.</MutedText>
      </div>
      <ErrorBanner message={error} />
      {canConfigure ? <Card className="p-4">
        <PanelTitle>Add a topic</PanelTitle>
        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Name">
              <TextInput value={name} onChange={(event) => setName(event.target.value)} required />
            </Field>
            <Field label="Short name (optional — we will make one from the name)">
              <TextInput value={topicSlug} onChange={(event) => setTopicSlug(event.target.value)} className="font-mono" />
            </Field>
          </div>
          <Field label="Description">
            <TextInput value={description} onChange={(event) => setDescription(event.target.value)} />
          </Field>
          <Button type="submit" variant="primary" disabled={create.isPending}>
            {create.isPending ? "Adding..." : "Add topic"}
          </Button>
        </form>
      </Card> : null}
      {topics.isLoading ? <MutedText>Loading topics...</MutedText> : null}
      {topics.error ? <ErrorBanner message={errorMessage(topics.error)} /> : null}
      <div className="space-y-3">
        {(topics.data ?? []).map((topic) =>
          editing?.slug === topic.slug ? (
            <Card key={topic.slug} className="p-4">
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  update.mutate(topic);
                }}
                className="grid gap-4 sm:grid-cols-[1fr_1fr_auto]"
              >
                <Field label="Name">
                  <TextInput value={editName} onChange={(event) => setEditName(event.target.value)} required />
                </Field>
                <Field label="Description">
                  <TextInput value={editDescription} onChange={(event) => setEditDescription(event.target.value)} />
                </Field>
                <div className="flex items-end gap-2">
                  <Button type="submit" variant="primary" disabled={update.isPending}>
                    Save
                  </Button>
                  <Button type="button" onClick={() => setEditing(null)}>
                    Cancel
                  </Button>
                </div>
              </form>
              <p className="mt-2 font-mono text-caption text-faint">The short name ({topic.slug}) cannot be changed later.</p>
            </Card>
          ) : (
            <Card key={topic.slug} className="p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="text-body font-semibold leading-5 text-foreground">{topic.name}</div>
                  <div className="mt-1 font-mono text-caption text-muted-foreground">{topic.slug}</div>
                  {topic.description ? <p className="mt-1 text-body leading-5 text-muted-foreground">{topic.description}</p> : null}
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
            </Card>
          ),
        )}
        {topics.data !== undefined && topics.data.length === 0 ? <MutedText>No topics yet. Add your first one above.</MutedText> : null}
      </div>
    </div>
  );
}
