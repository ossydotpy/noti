import { CaretDown } from "@phosphor-icons/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent, type ReactNode } from "react";
import { listTemplates, putTemplate, type Template } from "../api/client";
import { MessagePreview } from "../components/MessagePreview";
import { Badge, Button, Card, PanelTitle, ErrorBanner, errorMessage, Field, MutedText, TextArea, TextInput } from "../components/ui";
import { parseJsonObject, renderTemplateString, stringifyJson } from "../render";
import { flattenTemplateVariables, mergeTemplateVariables, templateVariableLabel, templateVariablePaths } from "../templateVariables";

type TemplateChannel = "*" | "push" | "sms";

const channelChoices: { value: TemplateChannel; label: string; caption: string }[] = [
  { value: "push", label: "Push", caption: "A lock screen alert from your app" },
  { value: "sms", label: "Text", caption: "A regular SMS on their phone" },
  { value: "*", label: "Both", caption: "The same words in both places" },
];

function channelFrom(value: string): TemplateChannel {
  return value === "push" || value === "sms" ? value : "*";
}

function channelLabel(value: string): string {
  if (value === "sms") {
    return "Text";
  }
  if (value === "push") {
    return "Push";
  }
  return "Push + text";
}

function ChannelPicker({ value, onChange }: { value: TemplateChannel; onChange: (channel: TemplateChannel) => void }) {
  return (
    <div role="radiogroup" aria-label="Send it as" className="grid gap-2 sm:grid-cols-3">
      {channelChoices.map((choice) => (
        <label
          key={choice.value}
          className={`flex cursor-pointer items-start gap-2.5 rounded-md border p-3 transition-colors duration-[85ms] ease-out ${
            value === choice.value ? "border-white/25 bg-white/[0.06]" : "border-white/[0.07] bg-[#1b1b1b] hover:border-white/15"
          }`}
        >
          <input
            type="radio"
            name="message-channel"
            value={choice.value}
            checked={value === choice.value}
            onChange={() => onChange(choice.value)}
            className="mt-0.5 size-3.5 shrink-0 accent-white"
          />
          <span className="min-w-0">
            <span className="block text-[13px] font-[530] leading-4 text-foreground">{choice.label}</span>
            <span className="mt-0.5 block text-[12px] leading-4 text-faint">{choice.caption}</span>
          </span>
        </label>
      ))}
    </div>
  );
}

function FormSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3 border-t border-white/[0.06] pt-5 first:border-t-0 first:pt-0">
      <h3 className="text-[13px] font-[530] leading-5 text-foreground-secondary">{title}</h3>
      {children}
    </section>
  );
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
  const [baseVariables, setBaseVariables] = useState<Record<string, unknown>>({});
  const [variableValues, setVariableValues] = useState<Record<string, string>>({});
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
      const trimmedPayload = dataPayloadText.trim();
      if (trimmedPayload !== "" && trimmedPayload !== "{}") {
        try {
          content["data_payload"] = parseJsonObject(trimmedPayload);
        } catch {
          throw new Error('App data must be a JSON object, like {"order_id": "123"}.');
        }
      }
      const variablePaths = templateVariablePaths([title, body, dataPayloadText]);
      return putTemplate(slug, name.trim(), {
        channel,
        description: description.trim() === "" ? null : description.trim(),
        content,
        variables: mergeTemplateVariables(baseVariables, variablePaths, variableValues),
      });
    },
    onSuccess: async (saved) => {
      const savedVariables = saved.variables ?? {};
      setEditingName(saved.name);
      setIsNew(false);
      setBaseVariables(savedVariables);
      setVariableValues(flattenTemplateVariables(savedVariables));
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
    setBaseVariables({});
    setVariableValues({});
    setError(null);
  }

  function startEdit(template: Template) {
    const variables = template.variables ?? {};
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
    setBaseVariables(variables);
    setVariableValues(flattenTemplateVariables(variables));
    setError(null);
  }

  function closeForm() {
    setEditingName(null);
    setIsNew(false);
  }

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    save.mutate();
  }

  const variablePaths = templateVariablePaths([title, body, dataPayloadText]);
  const sample: Record<string, unknown> = {
    ...mergeTemplateVariables(baseVariables, variablePaths, variableValues),
    subscriber: { first_name: "Ada", last_name: "Lovelace", email: "ada@example.com", external_id: "user_123" },
  };
  const previewTitle = renderTemplateString(title, sample);
  const previewBody = renderTemplateString(body, sample);

  const showForm = isNew || editingName !== null;

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <PanelTitle>Messages</PanelTitle>
          <MutedText className="mt-1">Save your wording once, then send it as a push notification, a text message, or both.</MutedText>
        </div>
        <Button variant="primary" onClick={startCreate} className={showForm ? "invisible" : ""}>
          New message
        </Button>
      </div>
      <ErrorBanner message={error} />
      {showForm ? (
        <Card className="p-5">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <PanelTitle>{isNew ? "Create a message" : `Edit ${editingName}`}</PanelTitle>
            <MutedText className="text-xs">The preview updates as you type.</MutedText>
          </div>
          <form onSubmit={handleSubmit}>
            <div className="mt-5 grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]">
              <div className="space-y-5">
                <FormSection title="The message">
                  <Field label="Headline (optional)" hint="The bold line above a push notification. Text messages leave it out.">
                    <TextInput value={title} onChange={(event) => setTitle(event.target.value)} placeholder="Your order has shipped" />
                  </Field>
                  <Field
                    label="Message"
                    hint={
                      <>
                        Add a blank like <span className="font-mono text-[11px] text-foreground-secondary">{"{{first_name}}"}</span> to insert a value.
                        Subscriber details such as{" "}
                        <span className="font-mono text-[11px] text-foreground-secondary">{"{{subscriber.first_name}}"}</span> fill in automatically.
                      </>
                    }
                  >
                    <TextArea rows={5} value={body} onChange={(event) => setBody(event.target.value)} required placeholder="Hi {{subscriber.first_name}}, your order is on its way." />
                  </Field>
                  {variablePaths.length > 0 ? (
                    <div className="rounded-md border border-white/[0.07] bg-[#1b1b1b] p-3">
                      <p className="text-[12px] font-[530] leading-4 text-foreground-secondary">Example values</p>
                      <p className="mt-1 text-[12px] leading-[18px] text-faint">Fill each blank to see a real message. These values are saved with it.</p>
                      <div className="mt-3 grid gap-3 sm:grid-cols-2">
                        {variablePaths.map((path) => (
                          <Field key={path} label={templateVariableLabel(path)}>
                            <TextInput
                              value={variableValues[path] ?? ""}
                              onChange={(event) => setVariableValues({ ...variableValues, [path]: event.target.value })}
                              placeholder="Example value"
                            />
                          </Field>
                        ))}
                      </div>
                    </div>
                  ) : null}
                  <Field label="Image link (optional)" hint="A public picture URL. Push shows it under the message; text sends it as a photo.">
                    <TextInput value={imageUrl} onChange={(event) => setImageUrl(event.target.value)} placeholder="https://example.com/photo.jpg" />
                  </Field>
                </FormSection>
                <FormSection title="Send it as">
                  <ChannelPicker value={channel} onChange={setChannel} />
                </FormSection>
                <FormSection title="For your team">
                  <Field
                    label="Message name"
                    hint={isNew ? "Your app uses this name when it sends the message, e.g. order_shipped." : "The name stays fixed after the first save."}
                  >
                    <TextInput value={name} disabled={!isNew} onChange={(event) => setName(event.target.value)} required className="font-mono" placeholder="order_shipped" />
                  </Field>
                  <Field label="Team note (optional)">
                    <TextInput value={description} onChange={(event) => setDescription(event.target.value)} placeholder="What this message is for" />
                  </Field>
                </FormSection>
                <details className="group rounded-md border border-white/[0.07] p-3">
                  <summary className="flex cursor-pointer list-none items-center justify-between text-[13px] font-[530] leading-5 text-foreground-secondary [&::-webkit-details-marker]:hidden">
                    Advanced options
                    <CaretDown size={14} className="text-faint transition-transform duration-[85ms] group-open:rotate-180" />
                  </summary>
                  <div className="mt-3">
                    <Field label="App data (optional)" hint="JSON your app receives with the message. People never see it.">
                      <TextArea rows={3} value={dataPayloadText} onChange={(event) => setDataPayloadText(event.target.value)} placeholder='{"order_id": "123"}' />
                    </Field>
                  </div>
                </details>
              </div>
              <div className="space-y-3">
                <div className="rounded-md bg-[#1b1b1b] p-4 ring-1 ring-white/[0.06]">
                  <div className="text-[12px] font-[530] leading-4 text-faint">Preview</div>
                  <div className="mt-3">
                    <MessagePreview appName={projectName} title={previewTitle} body={previewBody} imageUrl={imageUrl} channel={channel} />
                  </div>
                </div>
                <p className="text-[12px] leading-[18px] text-faint">
                  Subscriber details use Ada Lovelace's profile. The example values above fill the blanks.
                </p>
              </div>
            </div>
            <div className="mt-6 flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-4">
              <Button type="submit" variant="primary" disabled={save.isPending}>
                {save.isPending ? "Saving..." : isNew ? "Create message" : "Save changes"}
              </Button>
              <Button type="button" onClick={closeForm}>
                Cancel
              </Button>
              <p className="w-full text-[12px] leading-[18px] text-faint sm:ml-auto sm:w-auto sm:max-w-[420px] sm:text-right">
                Changing the message, where it's sent, or example values creates a new version. A team note change alone does not.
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
                  <Badge tone="neutral">{channelLabel(template.channel)}</Badge>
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
