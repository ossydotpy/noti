import { MessagePreview } from "../../components/MessagePreview";
import { Button, Card, ErrorBanner, Field, MutedText, PanelTitle, Select, TextArea, TextInput, errorMessage } from "../../components/ui";
import { templateVariableLabel } from "../../templateVariables";
import { allChannels, channelLabels } from "./types";
import type { SendWorkflow } from "./useSendWorkflow";

export function SendComposer({ workflow, projectName }: { workflow: SendWorkflow; projectName: string }) {
  const {
    audience,
    setAudience,
    externalID,
    setExternalID,
    topicSlug,
    setTopicSlug,
    selectedChannels,
    setSelectedChannels,
    source,
    setSource,
    templateName,
    templatePaths,
    variableValues,
    setVariableValues,
    title,
    setTitle,
    body,
    setBody,
    imageUrl,
    setImageUrl,
    dataPayloadText,
    setDataPayloadText,
    priority,
    setPriority,
    fallbackToSMS,
    setFallbackToSMS,
    category,
    setCategory,
    actionURL,
    setActionURL,
    expiresAt,
    setExpiresAt,
    confirmSlug,
    setConfirmSlug,
    error,
    topics,
    templates,
    templateChannel,
    probe,
    selectedTemplate,
    channelReason,
    effectiveChannels,
    audienceReady,
    messageValid,
    canReview,
    dataPayloadError,
    previewTitle,
    previewBody,
    sourceImage,
    markDirty,
    selectTemplate,
    startReview,
  } = workflow;

  return (
    <div className="space-y-4">
      <div>
        <PanelTitle>Send a message</PanelTitle>
        <MutedText className="mt-1">Choose who receives it, where it goes, and what it says.</MutedText>
      </div>
      <ErrorBanner message={error} />
      {probe.error ? <ErrorBanner message={errorMessage(probe.error)} /> : null}
      <Card className="space-y-6 p-5">
        <section className="space-y-3">
          <h3 className="text-[13px] font-[530] leading-5 text-foreground-secondary">Audience</h3>
          <div role="radiogroup" aria-label="Audience" className="grid gap-2 sm:grid-cols-3">
            {[
              { value: "subscriber" as const, label: "One person", caption: "Send to one subscriber by their external ID" },
              { value: "topic" as const, label: "A topic", caption: "Send to everyone who follows a topic" },
              { value: "all" as const, label: "Everyone", caption: "Send to every active subscriber" },
            ].map((choice) => (
              <label
                key={choice.value}
                className={`flex cursor-pointer items-start gap-2.5 rounded-md border p-3 transition-colors duration-[85ms] ease-out ${
                  audience === choice.value ? "border-white/25 bg-white/[0.06]" : "border-white/[0.07] bg-[#1b1b1b] hover:border-white/15"
                }`}
              >
                <input
                  type="radio"
                  name="send-audience"
                  value={choice.value}
                  checked={audience === choice.value}
                  onChange={() => {
                    setAudience(choice.value);
                    setConfirmSlug("");
                    markDirty();
                  }}
                  className="mt-0.5 size-3.5 shrink-0 accent-white"
                />
                <span className="min-w-0">
                  <span className="block text-[13px] font-[530] leading-4 text-foreground">{choice.label}</span>
                  <span className="mt-0.5 block text-[12px] leading-4 text-faint">{choice.caption}</span>
                </span>
              </label>
            ))}
          </div>
          {audience === "subscriber" ? (
            <Field label="Subscriber external ID" hint="The ID your app uses for this person. noti does not show their profile here.">
              <TextInput value={externalID} onChange={(event) => { setExternalID(event.target.value); markDirty(); }} placeholder="user_123" className="font-mono" />
            </Field>
          ) : null}
          {audience === "topic" ? (
            <Field label="Topic">
              <Select value={topicSlug} onChange={(event) => { setTopicSlug(event.target.value); markDirty(); }}>
                <option value="">Choose a topic</option>
                {(topics.data ?? []).map((topic) => (
                  <option key={topic.slug} value={topic.slug}>
                    {topic.name}
                  </option>
                ))}
              </Select>
            </Field>
          ) : null}
          {audience === "subscriber" && probe.data?.subscriber ? (
            <p className="text-[12px] leading-[18px] text-faint">
              {probe.data.subscriber.exists
                ? `Can receive: ${probe.data.subscriber.has_push_device ? "push " : ""}${probe.data.subscriber.has_phone ? "text " : ""}in-app`
                : "This subscriber was not found in this project."}
            </p>
          ) : null}
        </section>

        <section className="space-y-3 border-t border-white/[0.06] pt-5">
          <h3 className="text-[13px] font-[530] leading-5 text-foreground-secondary">Channels</h3>
          <div className="grid gap-2 sm:grid-cols-3">
            {allChannels.map((channel) => {
              const reason = channelReason(channel);
              const disabled = reason !== null || !probe.data;
              return (
                <label
                  key={channel}
                  className={`flex items-start gap-2.5 rounded-md border p-3 transition-colors duration-[85ms] ease-out ${
                    selectedChannels.includes(channel) ? "border-white/25 bg-white/[0.06]" : "border-white/[0.07] bg-[#1b1b1b]"
                  } ${disabled ? "opacity-50" : "cursor-pointer hover:border-white/15"}`}
                >
                  <input
                    type="checkbox"
                    checked={selectedChannels.includes(channel)}
                    disabled={disabled}
                    onChange={(event) => {
                      setSelectedChannels((previous) => event.target.checked ? [...previous, channel] : previous.filter((entry) => entry !== channel));
                      markDirty();
                    }}
                    className="mt-0.5 size-3.5 shrink-0 accent-white"
                  />
                  <span className="min-w-0">
                    <span className="block text-[13px] font-[530] leading-4 text-foreground">{channelLabels[channel]}</span>
                    <span className="mt-0.5 block text-[12px] leading-4 text-faint">
                      {reason ?? `${probe.data?.channels?.find((entry) => entry.channel === channel)?.recipient_count ?? 0} reachable`}
                    </span>
                  </span>
                </label>
              );
            })}
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <label className="flex items-center gap-2 text-[13px] leading-5 text-foreground-secondary">
              <input
                type="checkbox"
                checked={fallbackToSMS}
                disabled={!effectiveChannels.includes("push")}
                onChange={(event) => { setFallbackToSMS(event.target.checked); markDirty(); }}
                className="size-3.5 accent-white"
              />
              Send a text message if push fails
            </label>
            <Field label="Priority">
              <Select value={priority} onChange={(event) => { setPriority(event.target.value === "high" ? "high" : "normal"); markDirty(); }} className="w-36">
                <option value="normal">Normal</option>
                <option value="high">High</option>
              </Select>
            </Field>
          </div>
        </section>

        <section className="space-y-3 border-t border-white/[0.06] pt-5">
          <h3 className="text-[13px] font-[530] leading-5 text-foreground-secondary">Message</h3>
          <div role="radiogroup" aria-label="Message source" className="flex gap-2">
            {[
              { value: "write" as const, label: "Write one" },
              { value: "saved" as const, label: "Saved message" },
            ].map((choice) => (
              <label key={choice.value} className={`flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-[13px] ${source === choice.value ? "border-white/25 bg-white/[0.06]" : "border-white/[0.07] bg-[#1b1b1b]"}`}>
                <input type="radio" name="message-source" value={choice.value} checked={source === choice.value} onChange={() => { setSource(choice.value); markDirty(); }} className="size-3.5 accent-white" />
                {choice.label}
              </label>
            ))}
          </div>
          {source === "saved" ? (
            <div className="space-y-3">
              <Field label="Saved message">
                <Select value={templateName} onChange={(event) => selectTemplate(event.target.value)}>
                  <option value="">Choose a saved message</option>
                  {(templates.data ?? []).map((template) => (
                    <option key={template.name} value={template.name}>
                      {template.name}
                    </option>
                  ))}
                </Select>
              </Field>
              {templatePaths.length > 0 ? (
                <div className="grid gap-3 sm:grid-cols-2">
                  {templatePaths.map((path) => (
                    <Field key={path} label={templateVariableLabel(path)}>
                      <TextInput value={variableValues[path] ?? ""} onChange={(event) => { setVariableValues({ ...variableValues, [path]: event.target.value }); markDirty(); }} placeholder="Value" />
                    </Field>
                  ))}
                </div>
              ) : null}
              {selectedTemplate ? <p className="text-[12px] leading-[18px] text-faint">The preview uses sample subscriber details. Values you leave empty use the saved defaults.</p> : null}
            </div>
          ) : (
            <div className="space-y-3">
              <Field label="Headline (optional)">
                <TextInput value={title} onChange={(event) => { setTitle(event.target.value); markDirty(); }} placeholder="Your order has shipped" />
              </Field>
              <Field label="Message">
                <TextArea rows={4} value={body} onChange={(event) => { setBody(event.target.value); markDirty(); }} placeholder="Hi {{subscriber.first_name}}, your order is on its way." />
              </Field>
              <Field label="Image link (optional)">
                <TextInput value={imageUrl} onChange={(event) => { setImageUrl(event.target.value); markDirty(); }} placeholder="https://example.com/photo.jpg" />
              </Field>
            </div>
          )}
          <details className="rounded-md border border-white/[0.07] p-3">
            <summary className="cursor-pointer text-[13px] font-[530] leading-5 text-foreground-secondary">Advanced options</summary>
            <div className="mt-3 space-y-3">
              {source === "write" ? (
                <Field label="App data (optional)" hint="JSON your app receives with the message. People never see it.">
                  <TextArea rows={3} value={dataPayloadText} onChange={(event) => { setDataPayloadText(event.target.value); markDirty(); }} placeholder='{"order_id": "123"}' />
                </Field>
              ) : null}
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="In-app category (optional)">
                  <TextInput value={category} onChange={(event) => { setCategory(event.target.value); markDirty(); }} placeholder="info" />
                </Field>
                <Field label="In-app action link (optional)">
                  <TextInput value={actionURL} onChange={(event) => { setActionURL(event.target.value); markDirty(); }} placeholder="https://example.com/orders/123" />
                </Field>
              </div>
              <Field label="In-app expiry (optional)">
                <TextInput type="datetime-local" value={expiresAt} onChange={(event) => { setExpiresAt(event.target.value); markDirty(); }} />
              </Field>
            </div>
          </details>
          {dataPayloadError ? <ErrorBanner message={dataPayloadError} /> : null}
        </section>

        <div className="flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-4">
          <Button variant="primary" disabled={!canReview} onClick={startReview}>
            Review and send
          </Button>
          {!audienceReady ? <MutedText className="text-xs">Choose an audience.</MutedText> : null}
          {audienceReady && effectiveChannels.length === 0 ? <MutedText className="text-xs">Choose at least one channel.</MutedText> : null}
          {audienceReady && !messageValid ? <MutedText className="text-xs">Write a message or choose a saved one.</MutedText> : null}
        </div>
      </Card>
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
        <div className="rounded-md bg-[#1b1b1b] p-4 ring-1 ring-white/[0.06]">
          <div className="text-[12px] font-[530] leading-4 text-faint">Live preview</div>
          <div className="mt-3">
            <MessagePreview message={{ appName: projectName, title: previewTitle, body: previewBody, imageUrl: sourceImage }} channel={templateChannel} />
          </div>
          <p className="mt-3 text-[12px] leading-[18px] text-faint">The preview uses sample subscriber details.</p>
        </div>
      </div>
    </div>
  );
}
