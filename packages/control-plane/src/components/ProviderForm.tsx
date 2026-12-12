import { useState, type FormEvent } from "react";
import type { Provider, ProviderType, ProviderWrite } from "../api/client";
import { Button, ErrorBanner, Field, MutedText, NumberInput, Select, TextInput } from "../components/ui";
import { humanizeName, parseProviderConfigSchema, providerConfigFormValues, providerConfigPayload } from "../render";

function secretRefValues(provider: Provider | null, type: ProviderType | undefined): Record<string, string> {
  const values: Record<string, string> = {};
  for (const logicalName of type?.required_secrets ?? []) {
    values[logicalName] = provider?.secret_env_refs?.[logicalName] ?? "";
  }
  return values;
}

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

  function selectType(nextType: string) {
    setType(nextType);
    const nextSelected = catalog.find((entry) => entry.type === nextType);
    setConfigValues(providerConfigFormValues(parseProviderConfigSchema(nextSelected?.config_schema), undefined));
    setSecretRefs(secretRefValues(null, nextSelected));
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

  return (
    <form onSubmit={handleSubmit} className="mt-4 space-y-4">
      <ErrorBanner message={error} />
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Delivery service">
          <Select value={type} disabled={editing !== null} onChange={(event) => selectType(event.target.value)}>
            {catalog.map((entry) => (
              <option key={entry.type} value={entry.type}>
                {humanizeName(entry.type)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Name within this project">
          <TextInput value={name} disabled={editing !== null} onChange={(event) => setName(event.target.value)} required className="font-mono" placeholder="production" />
        </Field>
        <Field label="Priority (lower is tried first)">
          <NumberInput value={priority} min={0} onChange={(event) => setPriority(event.target.value)} />
        </Field>
        <label className="flex items-end gap-2 rounded-md pb-2 has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus">
          <input
            type="checkbox"
            checked={isActive}
            onChange={(event) => setIsActive(event.target.checked)}
            className="size-4 rounded border-line-strong bg-field accent-foreground"
          />
          <span className="text-body text-muted-foreground">Use this delivery service</span>
        </label>
      </div>
      {Object.keys(schema.properties).length > 0 ? (
        <div className="grid gap-4 sm:grid-cols-2">
          {Object.entries(schema.properties).map(([key, property]) =>
            property.type === "boolean" ? (
              <label key={key} className="flex items-end gap-2 rounded-md pb-2 has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus">
                <input
                  type="checkbox"
                  checked={configValues[key] === true}
                  onChange={(event) => setConfigValues({ ...configValues, [key]: event.target.checked })}
                  className="size-4 rounded border-line-strong bg-field accent-foreground"
                />
                <span className="text-body text-muted-foreground">{humanizeName(key)}</span>
              </label>
            ) : (
              <Field key={key} label={humanizeName(key)}>
                <TextInput
                  value={typeof configValues[key] === "string" ? configValues[key] : ""}
                  onChange={(event) => setConfigValues({ ...configValues, [key]: event.target.value })}
                  required={schema.required.includes(key)}
                />
              </Field>
            ),
          )}
        </div>
      ) : null}
      {(selected?.required_secrets ?? []).length > 0 ? (
        <div>
          <div className="grid gap-4 sm:grid-cols-2">
            {(selected?.required_secrets ?? []).map((logicalName) => (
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
          <MutedText className="mt-2 text-caption text-faint">The server reads these values from its own environment. Only the variable names are saved.</MutedText>
        </div>
      ) : null}
      <div className="flex gap-2">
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
