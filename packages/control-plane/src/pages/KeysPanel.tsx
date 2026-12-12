import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { createProjectAPIKey, listProjectAPIKeys, revokeProjectAPIKey, type ProjectAPIKey } from "../api/client";
import { Button, Card, PanelTitle, ConfirmDialog, ErrorBanner, errorMessage, Field, formatDateTime, MutedText, NumberInput, TextInput } from "../components/ui";

export function KeysPanel({ slug, canConfigure }: { slug: string; canConfigure: boolean }) {
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [expiresInDays, setExpiresInDays] = useState("");
  const [createdKey, setCreatedKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pendingRevoke, setPendingRevoke] = useState<ProjectAPIKey | null>(null);
  const keys = useQuery({ queryKey: ["project-api-keys", slug], queryFn: () => listProjectAPIKeys(slug) });

  const create = useMutation({
    mutationFn: async () => {
      const days = expiresInDays.trim() === "" ? undefined : Number(expiresInDays);
      return createProjectAPIKey(slug, name.trim(), days);
    },
    onSuccess: async (created) => {
      setCreatedKey(created.api_key);
      setName("");
      setExpiresInDays("");
      setError(null);
      await queryClient.invalidateQueries({ queryKey: ["project-api-keys", slug] });
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  const revoke = useMutation({
    mutationFn: (prefix: string) => revokeProjectAPIKey(slug, prefix),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["project-api-keys", slug] });
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    create.mutate();
  }

  return (
    <div className="space-y-4">
      <PanelTitle>Sending keys</PanelTitle>
      <p className="text-[14px] leading-5 text-muted-foreground">Your app uses a sending key to ask noti to send messages. Keep it private: anyone who has it can send messages as this project.</p>
      <ErrorBanner message={error} />
      {createdKey ? (
        <div className="rounded-md border border-warning-border bg-warning-surface p-4">
          <div className="text-[14px] font-[600] leading-5 text-warning">Save this key somewhere safe now — you will not see it again.</div>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            <code className="break-all rounded-md bg-[#1b1b1b] px-2 py-1 font-mono text-[13px] text-foreground ring-1 ring-white/[0.16]">{createdKey}</code>
            <Button
              type="button"
              onClick={() => {
                void navigator.clipboard?.writeText(createdKey);
              }}
            >
              Copy key
            </Button>
            <Button type="button" variant="ghost" onClick={() => setCreatedKey(null)}>
              Dismiss
            </Button>
          </div>
        </div>
      ) : null}
      {canConfigure ? <Card className="p-4">
        <PanelTitle>Make a new sending key</PanelTitle>
        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Name it, so you remember where it is used">
              <TextInput value={name} onChange={(event) => setName(event.target.value)} placeholder="My app server" required />
            </Field>
            <Field label="Stop working after (days, optional)">
              <NumberInput value={expiresInDays} onChange={(event) => setExpiresInDays(event.target.value)} min={1} />
            </Field>
          </div>
          <Button type="submit" variant="primary" disabled={create.isPending}>
            {create.isPending ? "Making..." : "Make key"}
          </Button>
        </form>
      </Card> : null}
      {keys.isLoading ? <MutedText>Loading your sending keys...</MutedText> : null}
      {keys.error ? <ErrorBanner message={errorMessage(keys.error)} /> : null}
      <div className="space-y-3">
        {(keys.data ?? []).map((key) => (
          <Card key={key.id} className="p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <div className="font-medium text-foreground">{key.name}</div>
                <div className="mt-1 font-mono text-[13px] text-muted-foreground">{key.key_prefix}</div>
                <div className="mt-1 text-[13px] text-faint">
                  Made {formatDateTime(key.created_at)} · Stops {key.expires_at ? formatDateTime(key.expires_at) : "never"} · Last used {formatDateTime(key.last_used_at)}
                  {key.revoked_at ? ` · Turned off ${formatDateTime(key.revoked_at)}` : ""}
                </div>
              </div>
              {canConfigure ? (
                <Button
                  variant="danger"
                  disabled={(key.revoked_at !== null && key.revoked_at !== undefined) || revoke.isPending}
                  onClick={() => setPendingRevoke(key)}
                >
                  Turn off
                </Button>
              ) : null}
            </div>
          </Card>
        ))}
        {keys.data !== undefined && keys.data.length === 0 ? <MutedText>No sending keys yet. Make one so your app can start sending.</MutedText> : null}
      </div>
      <ConfirmDialog
        open={pendingRevoke !== null}
        title="Turn off this sending key?"
        description={pendingRevoke ? `Turn off the key starting ${pendingRevoke.key_prefix}? Your app will no longer be able to send with it.` : ""}
        confirmLabel="Turn off"
        onConfirm={() => {
          if (pendingRevoke) {
            revoke.mutate(pendingRevoke.key_prefix);
          }
          setPendingRevoke(null);
        }}
        onOpenChange={(open) => {
          if (!open) {
            setPendingRevoke(null);
          }
        }}
      />
    </div>
  );
}
