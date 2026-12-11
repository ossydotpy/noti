import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { listTemplates, putTemplate, type Template } from "../api/client";
import { MessagePreview } from "../components/MessagePreview";
import { Badge, Button, Card, PanelTitle, ErrorBanner, errorMessage, Field, MutedText, Select, TextArea, TextInput } from "../components/ui";
import { parseJsonObject, renderTemplateString, stringifyJson } from "../render";

type TemplateChannel = "*" | "push" | "sms";

function channelFrom(value: string): TemplateChannel {
  return value === "push" || value === "sms" ? value : "*";
}

export function TemplatesPanel({ slug, projectName }: { slug: string; projectName: string }) {
  const queryClient = useQueryClient();
  const [editingName, setEditingName] = useState<string | null>(null);
  const [isNew, setIsNew] = useState(false);
  const [name, setName] = useState("");
  const [channel, setChannel] = useState<TemplateChannel>("*");
  const [description, setDescription] = useState("");
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [imageUrl, setImageUrl] = useState("");
  const [dataPayloadText, setDataPayloadText] = useState("{}");
  const [variablesText, setVariablesText] = useState("{}");
  const [sampleText, setSampleText] = useState("{}");
  const [error, setError] = useState<string | null>(null);
  const templates = useQuery({ queryKey: ["templates", slug], queryFn: () => listTemplates(slug) });

  const save = useMutation({
    mutationFn: async () => {
      const content: Record<string, unknown> = { body };
      if (title.trim() !== "") {
        content["title"] = title;
      }
      if (imageUrl.trim() !== "") {
        content["image_url"] = imageUrl.trim();
      }
      if (dataPayloadText.trim() !== "" && dataPayloadText.trim() !== "{}") {
        content["data_payload"] = parseJsonObject(dataPayloadText);
      }
      return putTemplate(slug, name.trim(), {
        channel,
        description: description.trim() === "" ? null : description.trim(),
        content,
        variables: parseJsonObject(variablesText),
      });
    },
    onSuccess: async (saved) => {
      setEditingName(saved.name);
      setIsNew(false);
      setError(null);
      await queryClient.invalidateQueries({ queryKey: ["templates", slug] });
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  function startCreate() {
    setEditingName(null);
    setIsNew(true);
    setName("");
    setChannel("*");
    setDescription("");
    setTitle("");
    setBody("");
    setImageUrl("");
    setDataPayloadText("{}");
    setVariablesText("{}");
    setSampleText("{}");
    setError(null);
  }

  function startEdit(template: Template) {
    setEditingName(template.name);
    setIsNew(false);
    setName(template.name);
    setChannel(channelFrom(template.channel));
    setDescription(template.description ?? "");
    setTitle(typeof template.content?.["title"] === "string" ? template.content["title"] : "");
    setBody(typeof template.content?.["body"] === "string" ? template.content["body"] : "");
    setImageUrl(typeof template.content?.["image_url"] === "string" ? template.content["image_url"] : "");
    const dataPayload = template.content?.["data_payload"];
    setDataPayloadText(stringifyJson(typeof dataPayload === "object" && dataPayload !== null ? dataPayload : {}));
    setVariablesText(stringifyJson(template.variables ?? {}));
    setSampleText(stringifyJson(template.variables ?? {}));
    setError(null);
  }

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    save.mutate();
  }

  let sample: Record<string, unknown> = {};
  let sampleError: string | null = null;
  try {
    sample = parseJsonObject(sampleText);
  } catch (caught) {
    sampleError = errorMessage(caught);
  }
  if (sample["subscriber"] === undefined) {
    sample = { ...sample, subscriber: { first_name: "Ada", last_name: "Lovelace", email: "ada@example.com", external_id: "user_123" } };
  }

  const previewTitle = renderTemplateString(title, sample);
  const previewBody = renderTemplateString(body, sample);

  const showForm = isNew || editingName !== null;

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <PanelTitle>Messages</PanelTitle>
          <MutedText className="mt-1">Reusable wording for the messages your project sends. Blanks like {"{{name}}"} get filled in when a message goes out.</MutedText>
        </div>
        <Button variant="primary" onClick={startCreate}>
          New message
        </Button>
      </div>
      <ErrorBanner message={error} />
      {showForm ? (
        <Card className="p-4">
          <PanelTitle>{isNew ? "New message" : `Edit ${editingName}`}</PanelTitle>
          <form onSubmit={handleSubmit} className="mt-4 grid gap-6 lg:grid-cols-2">
            <div className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Name">
                  <TextInput value={name} disabled={!isNew} onChange={(event) => setName(event.target.value)} required className="font-mono" />
                </Field>
                <Field label="Send by">
                  <Select value={channel} onChange={(event) => setChannel(channelFrom(event.target.value))}>
                    <option value="*">Push notifications and text messages</option>
                    <option value="push">Push notifications only</option>
                    <option value="sms">Text messages only</option>
                  </Select>
                </Field>
              </div>
              <Field label="Description (optional)">
                <TextInput value={description} onChange={(event) => setDescription(event.target.value)} />
              </Field>
              <Field label="Headline (optional)">
                <TextInput value={title} onChange={(event) => setTitle(event.target.value)} />
              </Field>
              <Field label="Message text">
                <TextArea rows={4} value={body} onChange={(event) => setBody(event.target.value)} required />
              </Field>
              <Field label="Picture link (optional)">
                <TextInput value={imageUrl} onChange={(event) => setImageUrl(event.target.value)} />
              </Field>
              <Field label="Extra information for your app (advanced, optional)">
                <TextArea rows={3} value={dataPayloadText} onChange={(event) => setDataPayloadText(event.target.value)} placeholder='{"order_id": "123"}' />
              </Field>
              <Field label="Default values for the blanks">
                <TextArea rows={3} value={variablesText} onChange={(event) => setVariablesText(event.target.value)} placeholder='{"name": "Ada"}' />
              </Field>
              <div className="flex gap-2">
                <Button type="submit" variant="primary" disabled={save.isPending}>
                  {save.isPending ? "Saving..." : "Save message"}
                </Button>
                <Button
                  type="button"
                  onClick={() => {
                    setEditingName(null);
                    setIsNew(false);
                  }}
                >
                  Close
                </Button>
              </div>
            </div>
            <div className="space-y-4">
              <Field label="Try it with these example values">
                <TextArea rows={6} value={sampleText} onChange={(event) => setSampleText(event.target.value)} placeholder='{"name": "Ada"}' />
              </Field>
              {sampleError ? <ErrorBanner message={sampleError} /> : null}
              <div className="rounded-md bg-[#1b1b1b] p-4 ring-1 ring-white/[0.06]">
                <div className="text-[12px] font-[530] leading-4 text-faint">See how it will look</div>
                <div className="mt-3">
                  <MessagePreview appName={projectName} title={previewTitle} body={previewBody} imageUrl={imageUrl} channel={channel} />
                </div>
              </div>
              <p className="text-[12px] leading-[18px] text-faint">
                Saving changes to the wording, where it is sent, or the default values counts as a new version. Changing only the description does not, and saving
                the same thing twice changes nothing.
              </p>
            </div>
          </form>
        </Card>
      ) : null}
      {templates.isLoading ? <MutedText>Loading your messages...</MutedText> : null}
      {templates.error ? <ErrorBanner message={errorMessage(templates.error)} /> : null}
      <div className="space-y-3">
        {(templates.data ?? []).map((template) => (
          <Card key={template.name} className="p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <div className="flex items-center gap-2">
                  <span className="text-[13px] font-[530] leading-5 text-foreground">{template.name}</span>
                  <Badge tone="neutral">Version {template.version}</Badge>
                  <Badge tone="neutral">{template.channel === "*" ? "All messages" : template.channel === "sms" ? "Text messages" : "Push notifications"}</Badge>
                </div>
                {template.description ? <p className="mt-1 text-[13px] leading-5 text-muted-foreground">{template.description}</p> : null}
                <p className="mt-2 text-[13px] leading-5 text-foreground-secondary">{typeof template.content?.["body"] === "string" ? template.content["body"] : ""}</p>
              </div>
              <Button onClick={() => startEdit(template)}>Edit</Button>
            </div>
          </Card>
        ))}
        {templates.data !== undefined && templates.data.length === 0 ? <MutedText>No saved messages yet. Create your first one above.</MutedText> : null}
      </div>
    </div>
  );
}
