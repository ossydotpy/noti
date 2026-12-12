import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import {
  createProvider,
  deleteProvider,
  listProviders,
  listProviderTypes,
  testSendProvider,
  updateProvider,
  type Provider,
  type ProviderWrite,
  type TestSendResult,
} from "../api/client";
import { ProviderForm } from "../components/ProviderForm";
import { Badge, Button, Card, ConfirmDialog, ErrorBanner, errorMessage, Field, formatDateTime, MutedText, PanelTitle, TextArea, TextInput } from "../components/ui";
import { humanizeName, parseJsonObject } from "../render";

function channelLabel(channel: string): string {
  if (channel === "push") {
    return "Push notifications";
  }
  if (channel === "sms") {
    return "Text messages (SMS)";
  }
  if (channel === "in_app") {
    return "In-app messages";
  }
  return humanizeName(channel);
}

export function ProvidersPanel({ slug, canConfigure }: { slug: string; canConfigure: boolean }) {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<Provider | null>(null);
  const [adding, setAdding] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Provider | null>(null);
  const [testTarget, setTestTarget] = useState<Provider | null>(null);
  const [testTo, setTestTo] = useState("");
  const [testTitle, setTestTitle] = useState("noti test");
  const [testBody, setTestBody] = useState("Hello from noti — this is a test message.");
  const [testData, setTestData] = useState("{}");
  const [testResult, setTestResult] = useState<TestSendResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const providers = useQuery({ queryKey: ["providers", slug], queryFn: () => listProviders(slug) });
  const catalog = useQuery({ queryKey: ["provider-types"], queryFn: listProviderTypes });

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: ["providers", slug] });
  };

  const save = useMutation({
    mutationFn: async (body: ProviderWrite) => {
      if (editing) {
        return updateProvider(slug, editing.type, editing.name, body);
      }
      return createProvider(slug, body);
    },
    onSuccess: async () => {
      setEditing(null);
      setAdding(false);
      setError(null);
      await invalidate();
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  const remove = useMutation({
    mutationFn: (provider: Provider) => deleteProvider(slug, provider.type, provider.name),
    onSuccess: async () => {
      setPendingDelete(null);
      setError(null);
      await invalidate();
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  const sendTest = useMutation({
    mutationFn: async (provider: Provider) => {
      let data: Record<string, string> | undefined;
      if (testData.trim() !== "") {
        const parsed = parseJsonObject(testData);
        data = {};
        for (const [key, value] of Object.entries(parsed)) {
          data[key] = String(value);
        }
      }
      return testSendProvider(slug, provider.type, provider.name, { to: testTo.trim(), title: testTitle, body: testBody, data });
    },
    onSuccess: (result) => setTestResult(result),
    onError: (caught) => setTestResult({ status: "failed", external_id: "", error_code: "", error_message: errorMessage(caught) }),
  });

  const channelOrder = ["push", "sms", "in_app"];
  const providersByChannel = [...channelOrder, ...[...new Set((providers.data ?? []).map((provider) => provider.channel))].filter((channel) => !channelOrder.includes(channel)).sort()]
    .map((channel) => ({ channel, providers: (providers.data ?? []).filter((provider) => provider.channel === channel) }))
    .filter((group) => group.providers.length > 0);

  const showForm = canConfigure && (adding || editing !== null);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <PanelTitle>Delivery services</PanelTitle>
          <MutedText className="mt-1">Delivery services send your push notifications and text messages for you. These are the ones configured for this project.</MutedText>
        </div>
        {canConfigure ? (
          <Button
            variant="primary"
            disabled={showForm || catalog.data === undefined}
            onClick={() => {
              setAdding(true);
              setEditing(null);
              setError(null);
            }}
          >
            Add delivery service
          </Button>
        ) : null}
      </div>
      <ErrorBanner message={error} />
      {showForm ? (
        <Card className="p-4">
          <PanelTitle>{editing ? `Edit ${editing.name}` : "New delivery service"}</PanelTitle>
          {catalog.error ? <ErrorBanner message={errorMessage(catalog.error)} /> : null}
          {catalog.data === undefined ? (
            <MutedText className="mt-2">Loading the delivery service choices...</MutedText>
          ) : (
            <ProviderForm
              key={editing ? `${editing.type}/${editing.name}` : "new"}
              catalog={catalog.data}
              editing={editing}
              submitting={save.isPending}
              onSave={(body) => save.mutate(body)}
              onCancel={() => {
                setAdding(false);
                setEditing(null);
              }}
            />
          )}
        </Card>
      ) : null}
      {canConfigure && testTarget ? (
        <Card className="p-4">
          <PanelTitle>Send a test message</PanelTitle>
          <MutedText className="mt-1">
            Sends one real message through {testTarget.name} so you can check it arrives. It is not saved in anyone's message history.
          </MutedText>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <Field label="Where to send it">
              <TextInput value={testTo} onChange={(event) => setTestTo(event.target.value)} className="font-mono" />
            </Field>
            <Field label="Headline">
              <TextInput value={testTitle} onChange={(event) => setTestTitle(event.target.value)} />
            </Field>
            <Field label="Message">
              <TextInput value={testBody} onChange={(event) => setTestBody(event.target.value)} />
            </Field>
            <Field label="Extra details (advanced, optional)">
              <TextArea rows={2} value={testData} onChange={(event) => setTestData(event.target.value)} placeholder='{"city": "Accra"}' />
            </Field>
          </div>
          <div className="mt-4 flex gap-2">
            <Button
              variant="primary"
              disabled={sendTest.isPending || testTo.trim() === ""}
              onClick={() => {
                setTestResult(null);
                sendTest.mutate(testTarget);
              }}
            >
              {sendTest.isPending ? "Sending..." : "Send the test"}
            </Button>
            <Button onClick={() => setTestTarget(null)}>Close</Button>
          </div>
          {testResult ? (
            <div className="mt-4 rounded-md bg-field px-3 py-2 text-body text-muted-foreground ring-1 ring-line">
              <span className="font-medium">{testResult.status === "sent" ? "Sent" : testResult.status === "failed" ? "Could not send" : testResult.status}</span>
              {testResult.external_id ? <span className="ml-2 font-mono text-caption">Reference: {testResult.external_id}</span> : null}
              {testResult.error_code ? <span className="ml-2 font-mono text-caption">Code: {testResult.error_code}</span> : null}
              {testResult.error_message ? <div className="mt-1 text-danger">{testResult.error_message}</div> : null}
            </div>
          ) : null}
        </Card>
      ) : null}
      {providers.isLoading ? <MutedText>Loading your delivery services...</MutedText> : null}
      {providers.error ? <ErrorBanner message={errorMessage(providers.error)} /> : null}
      <div className="space-y-6">
        {providersByChannel.map(({ channel, providers: channelProviders }) => (
          <section key={channel} className="space-y-3">
            <div className="flex items-baseline gap-2">
              <h3 className="text-body font-semibold text-muted-foreground">{channelLabel(channel)}</h3>
              <span className="text-caption text-faint">{channelProviders.length} configured</span>
            </div>
            {channelProviders.map((provider) => (
          <Card key={`${provider.type}/${provider.name}`} className="p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <div className="text-body font-semibold text-foreground">
                  {humanizeName(provider.type)} / {provider.name}
                </div>
                <div className="mt-1 text-caption text-muted-foreground">
                  order {provider.priority} · added {formatDateTime(provider.created_at)}
                </div>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {Object.entries(provider.secret_status ?? {}).map(([logical, status]) => (
                    <Badge key={logical} tone={status === "set" ? "green" : "red"}>
                      {humanizeName(logical)}: {status === "set" ? "ready" : "missing"}
                    </Badge>
                  ))}
                  {provider.is_active ? <Badge tone="neutral">Turned on</Badge> : <Badge tone="amber">Turned off</Badge>}
                </div>
                <div className="mt-2 font-mono text-caption text-faint">
                  {Object.entries(provider.secret_env_refs ?? {})
                    .map(([logical, envName]) => `${humanizeName(logical)} from ${envName}`)
                    .join(", ")}
                </div>
              </div>
              {canConfigure ? (
                <div className="flex flex-wrap gap-2">
                  <Button
                    onClick={() => {
                      setTestTarget(provider);
                      setTestResult(null);
                    }}
                  >
                    Send a test
                  </Button>
                  <Button
                    onClick={() => {
                      setEditing(provider);
                      setAdding(false);
                      setError(null);
                    }}
                  >
                    Edit
                  </Button>
                  <Button variant="danger" onClick={() => setPendingDelete(provider)}>
                    Remove
                  </Button>
                </div>
              ) : null}
            </div>
          </Card>
            ))}
          </section>
        ))}
        {providers.data !== undefined && providers.data.length === 0 ? (
          <MutedText>No delivery services are configured yet. Add one to start sending.</MutedText>
        ) : null}
      </div>
      <ConfirmDialog
        open={pendingDelete !== null}
        title="Remove this delivery service?"
        description={pendingDelete ? `Remove ${pendingDelete.type}/${pendingDelete.name}? Messages that rely on it will not be delivered.` : ""}
        confirmLabel="Remove"
        onConfirm={() => {
          if (pendingDelete) {
            remove.mutate(pendingDelete);
          }
        }}
        onOpenChange={(open) => {
          if (!open) {
            setPendingDelete(null);
          }
        }}
      />
    </div>
  );
}
