import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo, useState, type FormEvent } from "react";
import { listTemplates, putTemplate, type Template } from "../api/client";
import { usePublishPreview } from "../components/previewRail";
import { Badge, Button, Card, ChoiceCard, Disclosure, PanelTitle, ErrorBanner, errorMessage, Field, MutedText, Stage, TextArea, TextInput } from "../components/ui";
import { parseJsonObject, renderTemplateString, stringifyJson } from "../render";
import { channelFrom, channelLabel, templateChannelChoices, type TemplateChannel } from "../templateChannel";
import { flattenTemplateVariables, mergeTemplateVariables, removeTemplateVariables, templateVariableLabel, templateVariablePaths } from "../templateVariables";

function ChannelPicker({ value, onChange }: { value: TemplateChannel; onChange: (channel: TemplateChannel) => void }) {
  return (
    <div role="radiogroup" aria-label="Send it as" className="grid gap-2 sm:grid-cols-3">
      {templateChannelChoices.map((choice) => (
        <ChoiceCard
          key={choice.value}
          checked={value === choice.value}
          label={choice.label}
          caption={choice.caption}
          control={
            <input
              type="radio"
              name="message-channel"
              value={choice.value}
              checked={value === choice.value}
              onChange={() => onChange(choice.value)}
              className="mt-0.5 size-3.5 shrink-0 accent-foreground"
            />
          }
        />
      ))}
    </div>
  );
}

type StageId = "message" | "channel" | "name";

export function TemplatesPanel({ slug, projectName, canConfigure }: { slug: string; projectName: string; canConfigure: boolean }) {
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
  const [loadedPaths, setLoadedPaths] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [openOverride, setOpenOverride] = useState<StageId | null>(null);
  const [committed, setCommitted] = useState({ message: false, channel: false });
  const templates = useQuery({ queryKey: ["templates", slug], queryFn: () => listTemplates(slug) });
  const variablePaths = templateVariablePaths([title, body]);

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
      return putTemplate(slug, name.trim(), {
        channel,
        description: description.trim() === "" ? null : description.trim(),
        content,
        variables: removeTemplateVariables(
          mergeTemplateVariables(baseVariables, variablePaths, variableValues),
          loadedPaths.filter((path) => !variablePaths.includes(path)),
        ),
      });
    },
    onSuccess: async (saved) => {
      const savedVariables = saved.variables ?? {};
      const savedTitle = typeof saved.content?.["title"] === "string" ? saved.content["title"] : "";
      const savedBody = typeof saved.content?.["body"] === "string" ? saved.content["body"] : "";
      setEditingName(saved.name);
      setIsNew(false);
      setBaseVariables(savedVariables);
      setVariableValues(flattenTemplateVariables(savedVariables));
      setLoadedPaths(templateVariablePaths([savedTitle, savedBody]));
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
    setLoadedPaths([]);
    setError(null);
    setOpenOverride(null);
    setCommitted({ message: false, channel: false });
  }

  function startEdit(template: Template) {
    const variables = template.variables ?? {};
    const loadedTitle = typeof template.content?.["title"] === "string" ? template.content["title"] : "";
    const loadedBody = typeof template.content?.["body"] === "string" ? template.content["body"] : "";
    setEditingName(template.name);
    setIsNew(false);
    setName(template.name);
    setChannel(channelFrom(template.channel));
    setDescription(template.description ?? "");
    setTitle(loadedTitle);
    setBody(loadedBody);
    setImageUrl(typeof template.content?.["image_url"] === "string" ? template.content["image_url"] : "");
    const dataPayload = template.content?.["data_payload"];
    setDataPayloadText(stringifyJson(typeof dataPayload === "object" && dataPayload !== null ? dataPayload : {}));
    setBaseVariables(variables);
    setVariableValues(flattenTemplateVariables(variables));
    setLoadedPaths(templateVariablePaths([loadedTitle, loadedBody]));
    setError(null);
    setOpenOverride(null);
    setCommitted({ message: false, channel: false });
  }

  function closeForm() {
    setEditingName(null);
    setIsNew(false);
  }

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    save.mutate();
  }

  const sample: Record<string, unknown> = {
    ...mergeTemplateVariables(baseVariables, variablePaths, variableValues),
    subscriber: { first_name: "Ada", last_name: "Lovelace", email: "ada@example.com", external_id: "user_123" },
  };
  const previewTitle = renderTemplateString(title, sample);
  const previewBody = renderTemplateString(body, sample);

  const messageComplete = body.trim() !== "";
  const derivedOpen: StageId = !messageComplete || !committed.message ? "message" : !committed.channel ? "channel" : "name";
  const openStage = openOverride ?? derivedOpen;
  const advancedCount = [imageUrl.trim(), dataPayloadText.trim() !== "" && dataPayloadText.trim() !== "{}" ? dataPayloadText : ""].filter(Boolean).length;

  function toggleStage(stage: StageId) {
    setOpenOverride(openStage === stage ? null : stage);
  }

  const showForm = canConfigure && (isNew || editingName !== null);

  const railPreview = useMemo(
    () => (showForm ? { message: { appName: projectName, title: previewTitle, body: previewBody, imageUrl }, channel } : null),
    [showForm, projectName, previewTitle, previewBody, imageUrl, channel],
  );
  usePublishPreview(railPreview);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <PanelTitle>Messages</PanelTitle>
          <MutedText className="mt-1">Save your wording once, then send it as a push notification, a text message, or both.</MutedText>
        </div>
        {canConfigure ? (
          <Button variant="primary" onClick={startCreate} className={showForm ? "invisible" : ""}>
            New message
          </Button>
        ) : null}
      </div>
      <ErrorBanner message={error} />
      {showForm ? (
        <Card className="animate-in fade-in slide-in-from-bottom-1 p-5 duration-200 ease-out motion-reduce:animate-none">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <PanelTitle>{isNew ? "Create a message" : `Edit ${editingName}`}</PanelTitle>
            <MutedText className="text-caption">The preview updates as you type.</MutedText>
          </div>
          <form onSubmit={handleSubmit}>
            <div className="mt-5">
              <div className="space-y-5">
                <Stage
                  step={1}
                  title="Message"
                  summary={body.trim() || undefined}
                  complete={messageComplete}
                  open={openStage === "message"}
                  onToggle={() => toggleStage("message")}
                  onCommit={() => setCommitted((previous) => (previous.message ? previous : { ...previous, message: true }))}
                >
                  <div className="space-y-3">
                    <Field label="Headline (optional)" hint="The bold line above a push notification. Text messages leave it out.">
                      <TextInput value={title} onChange={(event) => setTitle(event.target.value)} placeholder="Your order has shipped" />
                    </Field>
                    <Field
                      label="Message"
                      hint={
                        <>
                          Add a blank like <span className="font-mono text-caption text-muted-foreground">{"{{first_name}}"}</span> to insert a value.
                          Subscriber details such as{" "}
                          <span className="font-mono text-caption text-muted-foreground">{"{{subscriber.first_name}}"}</span> fill in automatically.
                        </>
                      }
                    >
                      <TextArea rows={5} value={body} onChange={(event) => setBody(event.target.value)} required placeholder="Hi {{subscriber.first_name}}, your order is on its way." />
                    </Field>
                    {variablePaths.length > 0 ? (
                      <div className="rounded-md border border-line bg-field p-3">
                        <p className="text-caption font-semibold text-muted-foreground">Default values</p>
                        <p className="mt-1 text-caption text-faint">
                          Fill each blank to set what goes out when your app doesn't supply a value. Headline and message values also shape the preview.
                        </p>
                        <div className="mt-3 grid gap-3 sm:grid-cols-2">
                          {variablePaths.map((path) => (
                            <Field key={path} label={templateVariableLabel(path)}>
                              <TextInput
                                value={variableValues[path] ?? ""}
                                onChange={(event) => setVariableValues({ ...variableValues, [path]: event.target.value })}
                                placeholder="Default value"
                              />
                            </Field>
                          ))}
                        </div>
                      </div>
                    ) : null}
                    <Disclosure title="Advanced options" summary={advancedCount > 0 ? `${advancedCount} set` : undefined}>
                      <div className="space-y-3">
                        <Field
                          label="Image link (optional)"
                          hint="A public picture URL. Push providers that support pictures show it under the message; text messages never include it."
                        >
                          <TextInput value={imageUrl} onChange={(event) => setImageUrl(event.target.value)} placeholder="https://example.com/photo.jpg" />
                        </Field>
                        <Field label="App data (optional)" hint="JSON your app receives with the message. People never see it.">
                          <TextArea rows={3} value={dataPayloadText} onChange={(event) => setDataPayloadText(event.target.value)} placeholder='{"order_id": "123"}' />
                        </Field>
                      </div>
                    </Disclosure>
                  </div>
                </Stage>
                <Stage
                  step={2}
                  title="Send it as"
                  summary={channelLabel(channel)}
                  complete={committed.channel}
                  locked={!messageComplete}
                  lockHint="Write the message first"
                  open={openStage === "channel"}
                  onToggle={() => toggleStage("channel")}
                  onCommit={() => setCommitted((previous) => (previous.channel ? previous : { ...previous, channel: true }))}
                >
                  <ChannelPicker value={channel} onChange={setChannel} />
                </Stage>
                <Stage
                  step={3}
                  title="Name it"
                  summary={name.trim() || undefined}
                  complete={!isNew || name.trim() !== ""}
                  locked={!messageComplete}
                  lockHint="Write the message first"
                  open={openStage === "name"}
                  onToggle={() => toggleStage("name")}
                >
                  <div className="space-y-3">
                    <Field
                      label="Message name"
                      hint={isNew ? "Your app uses this name when it sends the message, e.g. order_shipped." : "The name stays fixed after the first save."}
                    >
                      <TextInput value={name} disabled={!isNew} onChange={(event) => setName(event.target.value)} required className="font-mono" placeholder="order_shipped" />
                    </Field>
                    <Field label="Team note (optional)">
                      <TextInput value={description} onChange={(event) => setDescription(event.target.value)} placeholder="What this message is for" />
                    </Field>
                  </div>
                </Stage>
              </div>
            </div>
            <div className="mt-6 flex flex-wrap items-center gap-2 border-t border-line pt-4">
              <Button type="submit" variant="primary" disabled={save.isPending}>
                {save.isPending ? "Saving..." : isNew ? "Create message" : "Save changes"}
              </Button>
              <Button type="button" onClick={closeForm}>
                Cancel
              </Button>
              <p className="w-full text-caption text-faint sm:ml-auto sm:w-auto sm:max-w-105 sm:text-right">
                Changing the message, where it's sent, or default values creates a new version. A team note change alone does not.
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
                  <span className="text-body font-semibold text-foreground">{template.name}</span>
                  <Badge tone="neutral">Version {template.version}</Badge>
                  <Badge tone="neutral">{channelLabel(channelFrom(template.channel))}</Badge>
                </div>
                {template.description ? <p className="mt-1 text-body text-muted-foreground">{template.description}</p> : null}
                <p className="mt-2 text-body text-muted-foreground">{typeof template.content?.["body"] === "string" ? template.content["body"] : ""}</p>
              </div>
              {canConfigure ? <Button onClick={() => startEdit(template)}>Edit</Button> : null}
            </div>
          </Card>
        ))}
        {templates.data !== undefined && templates.data.length === 0 ? <MutedText>No saved messages yet. Create your first one above.</MutedText> : null}
      </div>
    </div>
  );
}
