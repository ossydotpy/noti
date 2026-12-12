import { useState, type FormEvent } from "react";
import type { Provider, ProviderType, ProviderWrite } from "../api/client";
import { Button, ChoiceCard, ErrorBanner, Field, MutedText, NumberInput, Stage, TextInput } from "../components/ui";
import { channelLabel, humanizeName, parseProviderConfigSchema, providerConfigFormValues, providerConfigPayload } from "../render";

function secretRefValues(provider: Provider | null, type: ProviderType | undefined): Record<string, string> {
  const values: Record<string, string> = {};
  for (const logicalName of type?.required_secrets ?? []) {
    values[logicalName] = provider?.secret_env_refs?.[logicalName] ?? "";
  }
  return values;
}

type StageId = "type" | "routing" | "config" | "secrets";

export function ProviderForm({
  catalog,
  editing,
  submitting,
  onSave,
  onCancel,
}: {
  catalog: ProviderType[];
  editing: Provider | null;
  submitting: boolean;
  onSave: (body: ProviderWrite) => void;
  onCancel: () => void;
}) {
  const [type, setType] = useState(editing?.type ?? catalog[0]?.type ?? "");
  const selected = catalog.find((entry) => entry.type === type);
  const schema = parseProviderConfigSchema(selected?.config_schema);
  const [name, setName] = useState(editing?.name ?? "");
  const [priority, setPriority] = useState(String(editing?.priority ?? 0));
  const [isActive, setIsActive] = useState(editing?.is_active ?? true);
  const [configValues, setConfigValues] = useState<Record<string, string | boolean>>(() => providerConfigFormValues(schema, editing?.config));
  const [secretRefs, setSecretRefs] = useState<Record<string, string>>(() => secretRefValues(editing, selected));
  const [error, setError] = useState<string | null>(null);
  const [openOverride, setOpenOverride] = useState<StageId | null>(null);
  const [committed, setCommitted] = useState({ type: editing !== null, routing: false, config: false });

  const requiredTextKeys = schema.required.filter((key) => schema.properties[key]?.type !== "boolean");
  const configFilled = requiredTextKeys.filter((key) => String(configValues[key] ?? "").trim() !== "").length;
  const configComplete = configFilled === requiredTextKeys.length;
  const secrets = selected?.required_secrets ?? [];
  const secretsFilled = secrets.filter((logicalName) => (secretRefs[logicalName] ?? "").trim() !== "").length;
  const routingComplete = editing !== null || name.trim() !== "";

  const derivedOpen: StageId = !committed.type
    ? "type"
    : !routingComplete || !committed.routing
      ? "routing"
      : !configComplete || !committed.config
        ? "config"
        : secrets.length > 0
          ? "secrets"
          : "config";
  const openStage = openOverride ?? derivedOpen;

  function toggleStage(stage: StageId) {
    setOpenOverride(openStage === stage ? null : stage);
  }

  const channelOrder = ["push", "sms", "in_app"];
  const catalogByChannel = [
    ...channelOrder,
    ...[...new Set(catalog.map((entry) => entry.channel))].filter((channel) => !channelOrder.includes(channel)).sort(),
  ]
    .map((channel) => ({ channel, entries: catalog.filter((entry) => entry.channel === channel) }))
    .filter((group) => group.entries.length > 0);

  function selectType(nextType: string) {
    setType(nextType);
    const nextSelected = catalog.find((entry) => entry.type === nextType);
    setConfigValues(providerConfigFormValues(parseProviderConfigSchema(nextSelected?.config_schema), undefined));
    setSecretRefs(secretRefValues(null, nextSelected));
    setCommitted((previous) => ({ type: previous.type, routing: false, config: false }));
    setError(null);
  }

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    const refs: Record<string, string> = {};
    for (const [logicalName, envName] of Object.entries(secretRefs)) {
      if (envName.trim() !== "") {
        refs[logicalName] = envName.trim();
      }
    }
    const priorityValue = Number(priority);
    if (!Number.isInteger(priorityValue) || priorityValue < 0) {
      setError("Priority must be a whole number of 0 or more.");
      return;
    }
    onSave({
      type,
      name: name.trim(),
      priority: priorityValue,
      is_active: isActive,
      config: providerConfigPayload(schema, configValues),
      secret_env_refs: refs,
    });
  }

  const textProperties = Object.entries(schema.properties).filter(([, property]) => property.type !== "boolean");
  const booleanProperties = Object.entries(schema.properties).filter(([, property]) => property.type === "boolean");

  return (
    <form onSubmit={handleSubmit} className="mt-4 space-y-5">
      <ErrorBanner message={error} />
      <Stage
        step={1}
        title="Delivery service"
        summary={selected ? `${humanizeName(selected.type)} · ${channelLabel(selected.channel)}` : undefined}
        complete={committed.type}
        open={openStage === "type"}
        onToggle={() => toggleStage("type")}
        onCommit={() => setCommitted((previous) => (previous.type ? previous : { ...previous, type: true }))}
      >
        {editing ? (
          <p className="text-body text-muted-foreground">
            {humanizeName(type)} · {channelLabel(selected?.channel ?? "")}. The service type cannot change after creation.
          </p>
        ) : (
          <div role="radiogroup" aria-label="Delivery service" className="space-y-4">
            {catalogByChannel.map(({ channel, entries }) => (
              <section key={channel} className="space-y-2">
                <h3 className="text-body font-semibold text-muted-foreground">{channelLabel(channel)}</h3>
                <div className="grid gap-2 sm:grid-cols-3">
                  {entries.map((entry) => (
                    <ChoiceCard
                      key={entry.type}
                      checked={type === entry.type}
                      label={humanizeName(entry.type)}
                      control={
                        <input
                          type="radio"
                          name="provider-type"
                          value={entry.type}
                          checked={type === entry.type}
                          onChange={() => selectType(entry.type)}
                          className="mt-0.5 size-3.5 shrink-0 accent-foreground"
                        />
                      }
                    />
                  ))}
                </div>
              </section>
            ))}
          </div>
        )}
      </Stage>
      <Stage
        step={2}
        title="Name and routing"
        summary={name.trim() ? `${name.trim()} · priority ${priority || "0"}` : undefined}
        complete={routingComplete}
        open={openStage === "routing"}
        onToggle={() => toggleStage("routing")}
        onCommit={() => setCommitted((previous) => (previous.routing ? previous : { ...previous, routing: true }))}
      >
        <div className="space-y-3">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Name within this project" hint={editing ? "The name stays fixed after creation." : undefined}>
              <TextInput value={name} disabled={editing !== null} onChange={(event) => setName(event.target.value)} required className="font-mono" placeholder="production" />
            </Field>
            <Field label="Priority (lower is tried first)">
              <NumberInput value={priority} min={0} onChange={(event) => setPriority(event.target.value)} />
            </Field>
          </div>
          <label className="flex items-center gap-2 rounded-md text-body text-muted-foreground has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus">
            <input
              type="checkbox"
              checked={isActive}
              onChange={(event) => setIsActive(event.target.checked)}
              className="size-4 rounded border-line-strong bg-field accent-foreground"
            />
            Use this delivery service
          </label>
        </div>
      </Stage>
      <Stage
        step={3}
        title="Configuration"
        summary={requiredTextKeys.length > 0 ? `${configFilled}/${requiredTextKeys.length} required set` : undefined}
        complete={configComplete}
        locked={!routingComplete}
        lockHint="Name the service first"
        open={openStage === "config"}
        onToggle={() => toggleStage("config")}
        onCommit={() => setCommitted((previous) => (previous.config ? previous : { ...previous, config: true }))}
      >
        {Object.keys(schema.properties).length === 0 ? (
          <MutedText>This service needs no extra settings.</MutedText>
        ) : (
          <div className="space-y-3">
            {textProperties.length > 0 ? (
              <div className="grid gap-4 sm:grid-cols-2">
                {textProperties.map(([key]) => (
                  <Field key={key} label={humanizeName(key)}>
                    <TextInput
                      value={typeof configValues[key] === "string" ? configValues[key] : ""}
                      onChange={(event) => setConfigValues({ ...configValues, [key]: event.target.value })}
                      required={schema.required.includes(key)}
                    />
                  </Field>
                ))}
              </div>
            ) : null}
            {booleanProperties.length > 0 ? (
              <div className="space-y-2">
                {booleanProperties.map(([key]) => (
                  <label key={key} className="flex items-center gap-2 rounded-md text-body text-muted-foreground has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus">
                    <input
                      type="checkbox"
                      checked={configValues[key] === true}
                      onChange={(event) => setConfigValues({ ...configValues, [key]: event.target.checked })}
                      className="size-4 rounded border-line-strong bg-field accent-foreground"
                    />
                    {humanizeName(key)}
                  </label>
                ))}
              </div>
            ) : null}
          </div>
        )}
      </Stage>
      {secrets.length > 0 ? (
        <Stage
          step={4}
          title="Secrets"
          summary={`${secretsFilled}/${secrets.length} set`}
          complete={secretsFilled === secrets.length}
          locked={!configComplete}
          lockHint="Fill the required settings first"
          open={openStage === "secrets"}
          onToggle={() => toggleStage("secrets")}
        >
          <div className="space-y-3">
            <MutedText className="text-caption text-faint">The server reads these values from its own environment. Only the variable names are saved.</MutedText>
            <div className="grid gap-4 sm:grid-cols-2">
              {secrets.map((logicalName) => (
                <Field key={logicalName} label={`${humanizeName(logicalName)} environment variable`}>
                  <TextInput
                    value={secretRefs[logicalName] ?? ""}
                    onChange={(event) => setSecretRefs({ ...secretRefs, [logicalName]: event.target.value })}
                    required
                    className="font-mono"
                    placeholder={logicalName.toUpperCase()}
                  />
                </Field>
              ))}
            </div>
          </div>
        </Stage>
      ) : null}
      <div className="flex flex-wrap gap-2 border-t border-line pt-4">
        <Button type="submit" variant="primary" disabled={submitting || catalog.length === 0}>
          {submitting ? "Saving..." : editing ? "Save changes" : "Add delivery service"}
        </Button>
        <Button type="button" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
