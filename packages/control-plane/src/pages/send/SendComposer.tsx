import { useMemo, useState } from "react";
import { usePublishPreview } from "../../components/previewRail";
import { Button, Card, ChoiceCard, Disclosure, ErrorBanner, Field, MutedText, PanelTitle, Select, Stage, TextArea, TextInput, errorMessage } from "../../components/ui";
import { templateVariableLabel } from "../../templateVariables";
import { allChannels, channelLabels } from "./types";
import type { SendWorkflow } from "./useSendWorkflow";

type StageId = "audience" | "channels" | "message";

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

  const railPreview = useMemo(
    () => ({ message: { appName: projectName, title: previewTitle, body: previewBody, imageUrl: sourceImage }, channel: templateChannel }),
    [projectName, previewTitle, previewBody, sourceImage, templateChannel],
  );
  usePublishPreview(railPreview);

  const [openOverride, setOpenOverride] = useState<StageId | null>(null);
  const [committed, setCommitted] = useState({ audience: false, channels: false });
  const channelsComplete = effectiveChannels.length > 0;
  const derivedOpen: StageId =
    !audienceReady || !committed.audience ? "audience" : !channelsComplete || !committed.channels ? "channels" : "message";
  const openStage = openOverride ?? derivedOpen;
  const channelsLocked = !audienceReady;
  const messageLocked = !audienceReady || !channelsComplete;

  function toggleStage(stage: StageId) {
    setOpenOverride(openStage === stage ? null : stage);
  }

  const audienceSummary =
    audience === "subscriber"
      ? externalID.trim()
        ? `One person · ${externalID.trim()}`
        : undefined
      : audience === "topic"
        ? topicSlug
          ? `Topic · ${topics.data?.find((topic) => topic.slug === topicSlug)?.name ?? topicSlug}`
          : undefined
        : "Everyone";
  const channelsSummary = channelsComplete
    ? `${effectiveChannels.map((channel) => channelLabels[channel]).join(", ")}${fallbackToSMS && effectiveChannels.includes("push") ? " · SMS fallback on" : ""}`
    : undefined;
  const messageSummary = source === "saved" ? (selectedTemplate?.name ?? "Saved message") : previewTitle.trim() || undefined;
  const advancedCount = [
    source === "write" ? imageUrl.trim() : "",
    source === "write" && dataPayloadText.trim() !== "" && dataPayloadText.trim() !== "{}" ? dataPayloadText : "",
    effectiveChannels.includes("in_app") ? category.trim() : "",
    effectiveChannels.includes("in_app") ? actionURL.trim() : "",
    effectiveChannels.includes("in_app") ? expiresAt : "",
  ].filter(Boolean).length;

  return (
    <div className="space-y-4">
      <div>
        <PanelTitle>Send a message</PanelTitle>
        <MutedText className="mt-1">Choose who receives it, where it goes, and what it says.</MutedText>
      </div>
      <ErrorBanner message={error} />
      {probe.error ? <ErrorBanner message={errorMessage(probe.error)} /> : null}
      <Card className="space-y-5 p-5">
        <Stage
          step={1}
          title="Audience"
          summary={audienceSummary}
          complete={audienceReady}
          open={openStage === "audience"}
          onToggle={() => toggleStage("audience")}
          onCommit={() => setCommitted((previous) => (previous.audience ? previous : { ...previous, audience: true }))}
        >
          <div className="space-y-3">
            <div role="radiogroup" aria-label="Audience" className="grid gap-2 sm:grid-cols-3">
              {[
                { value: "subscriber" as const, label: "One person", caption: "Send to one subscriber by their external ID" },
                { value: "topic" as const, label: "A topic", caption: "Send to everyone who follows a topic" },
                { value: "all" as const, label: "Everyone", caption: "Send to every active subscriber" },
              ].map((choice) => (
                <ChoiceCard
                  key={choice.value}
                  checked={audience === choice.value}
                  label={choice.label}
                  caption={choice.caption}
                  control={
                    <input
                      type="radio"
                      name="send-audience"
                      value={choice.value}
                      checked={audience === choice.value}
                      onChange={() => {
                        setAudience(choice.value);
                        setConfirmSlug("");
                        setOpenOverride(null);
                        setCommitted({ audience: false, channels: false });
                        markDirty();
                      }}
                      className="mt-0.5 size-3.5 shrink-0 accent-foreground"
                    />
                  }
                />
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
              <p className="text-caption text-faint">
                {probe.data.subscriber.exists
                  ? `Can receive: ${probe.data.subscriber.has_push_device ? "push " : ""}${probe.data.subscriber.has_phone ? "text " : ""}in-app`
                  : "This subscriber was not found in this project."}
              </p>
            ) : null}
          </div>
        </Stage>

        <Stage
          step={2}
          title="Channels"
          summary={channelsSummary}
          complete={channelsComplete}
          locked={channelsLocked}
          lockHint="Choose an audience first"
          open={openStage === "channels"}
          onToggle={() => toggleStage("channels")}
          onCommit={() => setCommitted((previous) => (previous.channels ? previous : { ...previous, channels: true }))}
        >
          <div className="space-y-3">
            <div className="grid gap-2 sm:grid-cols-3">
              {allChannels.map((channel) => {
                const reason = channelReason(channel);
                const disabled = reason !== null || !probe.data;
                return (
                  <ChoiceCard
                    key={channel}
                    checked={selectedChannels.includes(channel)}
                    disabled={disabled}
                    label={channelLabels[channel]}
                    caption={reason ?? `${probe.data?.channels?.find((entry) => entry.channel === channel)?.recipient_count ?? 0} reachable`}
                    control={
                      <input
                        type="checkbox"
                        checked={selectedChannels.includes(channel)}
                        disabled={disabled}
                        onChange={(event) => {
                          setSelectedChannels((previous) => event.target.checked ? [...previous, channel] : previous.filter((entry) => entry !== channel));
                          markDirty();
                        }}
                        className="mt-0.5 size-3.5 shrink-0 accent-foreground"
                      />
                    }
                  />
                );
              })}
            </div>
            {effectiveChannels.includes("push") ? (
              <label className="flex items-center gap-2 rounded-md text-body text-muted-foreground has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus">
                <input
                  type="checkbox"
                  checked={fallbackToSMS}
                  onChange={(event) => { setFallbackToSMS(event.target.checked); markDirty(); }}
                  className="size-3.5 accent-foreground"
                />
                Send a text message if push fails
              </label>
            ) : null}
            <Disclosure title="Channel options" summary={priority === "high" ? "High priority" : undefined}>
              <Field label="Priority">
                <Select value={priority} onChange={(event) => { setPriority(event.target.value === "high" ? "high" : "normal"); markDirty(); }} className="w-36">
                  <option value="normal">Normal</option>
                  <option value="high">High</option>
                </Select>
              </Field>
            </Disclosure>
          </div>
        </Stage>

        <Stage
          step={3}
          title="Message"
          summary={messageSummary}
          complete={messageValid}
          locked={messageLocked}
          lockHint={audienceReady ? "Choose a channel first" : "Choose an audience first"}
          open={openStage === "message"}
          onToggle={() => toggleStage("message")}
        >
          <div className="space-y-3">
            <div role="radiogroup" aria-label="Message source" className="flex gap-2">
              {[
                { value: "write" as const, label: "Write one" },
                { value: "saved" as const, label: "Saved message" },
              ].map((choice) => (
                <label key={choice.value} className={`flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-body has-focus-visible:outline-none has-focus-visible:ring-2 has-focus-visible:ring-focus ${source === choice.value ? "border-line-strong bg-fill" : "border-line bg-field"}`}>
                  <input type="radio" name="message-source" value={choice.value} checked={source === choice.value} onChange={() => { setSource(choice.value); markDirty(); }} className="size-3.5 accent-foreground" />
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
                {selectedTemplate ? <p className="text-caption text-faint">The preview uses sample subscriber details. Values you leave empty use the saved defaults.</p> : null}
              </div>
            ) : (
              <div className="space-y-3">
                <Field label="Headline (optional)">
                  <TextInput value={title} onChange={(event) => { setTitle(event.target.value); markDirty(); }} placeholder="Your order has shipped" />
                </Field>
                <Field label="Message">
                  <TextArea rows={4} value={body} onChange={(event) => { setBody(event.target.value); markDirty(); }} placeholder="Hi {{subscriber.first_name}}, your order is on its way." />
                </Field>
              </div>
            )}
            <Disclosure title="Advanced options" summary={advancedCount > 0 ? `${advancedCount} set` : undefined}>
              <div className="space-y-3">
                {source === "write" ? (
                  <>
                    <Field label="Image link (optional)">
                      <TextInput value={imageUrl} onChange={(event) => { setImageUrl(event.target.value); markDirty(); }} placeholder="https://example.com/photo.jpg" />
                    </Field>
                    <Field label="App data (optional)" hint="JSON your app receives with the message. People never see it.">
                      <TextArea rows={3} value={dataPayloadText} onChange={(event) => { setDataPayloadText(event.target.value); markDirty(); }} placeholder='{"order_id": "123"}' />
                    </Field>
                  </>
                ) : null}
                {effectiveChannels.includes("in_app") ? (
                  <>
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
                  </>
                ) : null}
              </div>
            </Disclosure>
            {dataPayloadError ? <ErrorBanner message={dataPayloadError} /> : null}
          </div>
        </Stage>

        <div className="flex flex-wrap items-center gap-2 border-t border-line pt-4">
          <Button variant="primary" disabled={!canReview} onClick={startReview}>
            Review and send
          </Button>
          {!audienceReady ? <MutedText className="text-caption">Choose an audience.</MutedText> : null}
          {audienceReady && effectiveChannels.length === 0 ? <MutedText className="text-caption">Choose at least one channel.</MutedText> : null}
          {audienceReady && effectiveChannels.length > 0 && !messageValid ? <MutedText className="text-caption">Write a message or choose a saved one.</MutedText> : null}
        </div>
      </Card>
    </div>
  );
}
