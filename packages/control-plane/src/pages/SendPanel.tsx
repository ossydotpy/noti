import { useMutation, useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { useEffect, useMemo, useState } from "react";
import {
  createAdminBroadcast,
  getAdminBroadcast,
  getAdminNotification,
  getNotificationBatch,
  listTemplates,
  listTopics,
  previewSend,
  sendSubscriberNotification,
  sendTopicNotification,
  type AdminBroadcast,
  type AdminNotification,
  type AdminNotificationDetail,
  type AdminTopicsSendResult,
  type NotificationBatch,
  type SendBody,
  type SendChannel,
  type SendContentBody,
  type SendPreview,
} from "../api/client";
import { MessagePreview } from "../components/MessagePreview";
import { Badge, Button, Card, ErrorBanner, Field, MutedText, PanelTitle, Select, TextArea, TextInput, errorMessage } from "../components/ui";
import { parseJsonObject, renderTemplateString } from "../render";
import { channelFrom, type TemplateChannel } from "../templateChannel";
import {
  flattenTemplateVariables,
  mergeTemplateVariables,
  templateVariableLabel,
  templateVariablePaths,
} from "../templateVariables";

type Step = "compose" | "review" | "result";
type Audience = "subscriber" | "topic" | "all";
type MessageSource = "saved" | "write";

type SendResult =
  | { kind: "subscriber"; notification: AdminNotification }
  | { kind: "topic"; result: AdminTopicsSendResult }
  | { kind: "broadcast"; broadcast: AdminBroadcast };

const channelLabels: Record<SendChannel, string> = {
  push: "Push",
  sms: "Text message",
  in_app: "In-app",
};

const allChannels: SendChannel[] = ["push", "sms", "in_app"];

function isTerminalNotification(status: string | undefined): boolean {
  return status === "completed" || status === "failed";
}

function isTerminalBroadcast(status: string | undefined): boolean {
  return status === "completed" || status === "failed" || status === "cancelled";
}

function newIdempotencyKey(): string {
  return crypto.randomUUID();
}

function audienceSignature(audience: Audience, externalID: string, topicSlug: string): string {
  return `${audience}:${externalID.trim()}:${topicSlug}`;
}

export function SendPanel({ slug, projectName, canSend }: { slug: string; projectName: string; canSend: boolean }) {
  const [step, setStep] = useState<Step>("compose");
  const [audience, setAudience] = useState<Audience>("subscriber");
  const [externalID, setExternalID] = useState("");
  const [topicSlug, setTopicSlug] = useState("");
  const [selectedChannels, setSelectedChannels] = useState<SendChannel[]>(["push", "in_app"]);
  const [source, setSource] = useState<MessageSource>("write");
  const [templateName, setTemplateName] = useState("");
  const [templateTitle, setTemplateTitle] = useState("");
  const [templateBody, setTemplateBody] = useState("");
  const [templateImage, setTemplateImage] = useState("");
  const [templateBaseVariables, setTemplateBaseVariables] = useState<Record<string, unknown>>({});
  const [templatePaths, setTemplatePaths] = useState<string[]>([]);
  const [variableValues, setVariableValues] = useState<Record<string, string>>({});
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [imageUrl, setImageUrl] = useState("");
  const [dataPayloadText, setDataPayloadText] = useState("{}");
  const [priority, setPriority] = useState<"normal" | "high">("normal");
  const [fallbackToSMS, setFallbackToSMS] = useState(false);
  const [category, setCategory] = useState("");
  const [actionURL, setActionURL] = useState("");
  const [expiresAt, setExpiresAt] = useState("");
  const [confirmSlug, setConfirmSlug] = useState("");
  const [idempotencyKey, setIdempotencyKey] = useState<string | null>(null);
  const [result, setResult] = useState<SendResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const topics = useQuery({ queryKey: ["topics", slug], queryFn: () => listTopics(slug) });
  const templates = useQuery({ queryKey: ["templates", slug], queryFn: () => listTemplates(slug) });

  const templateChannel: TemplateChannel = source === "saved" ? channelFrom(templates.data?.find((entry) => entry.name === templateName)?.channel ?? "*") : "*";

  const audienceValid = audience === "all" || (audience === "subscriber" ? externalID.trim() !== "" : topicSlug !== "");
  const probeBody = useMemo(() => {
    if (audience === "subscriber") {
      return { audience: { type: audience, subscriber_external_id: externalID.trim() }, channels: allChannels };
    }
    if (audience === "topic") {
      return { audience: { type: audience, topic_slug: topicSlug }, channels: allChannels };
    }
    return { audience: { type: audience }, channels: allChannels };
  }, [audience, externalID, topicSlug]);
  const probe = useQuery({
    queryKey: ["send-probe", slug, audienceSignature(audience, externalID, topicSlug)],
    queryFn: () => previewSend(slug, probeBody),
    enabled: audienceValid,
  });

  const probeChannels = probe.data?.channels ?? [];
  const compatibility = (channel: SendChannel): boolean => templateChannel === "*" || templateChannel === channel;
  const reachable = (channel: SendChannel): boolean => {
    const entry = probeChannels.find((item) => item.channel === channel);
    return entry !== undefined && entry.configured && entry.recipient_count > 0;
  };
  const channelReason = (channel: SendChannel): string | null => {
    if (!compatibility(channel)) {
      return templateChannel === "sms" ? "This message is for text messages." : "This message is for push notifications.";
    }
    const entry = probeChannels.find((item) => item.channel === channel);
    if (!entry) {
      return "Check the audience to see this channel.";
    }
    if (!entry.configured) {
      return channel === "sms" ? "No text message service is configured." : "No push delivery service is configured.";
    }
    if (entry.recipient_count === 0) {
      if (audience === "subscriber") {
        return channel === "sms" ? "This subscriber has no phone number." : channel === "push" ? "This subscriber has no active device." : "This subscriber cannot receive this.";
      }
      return "No one in this audience can be reached on this channel.";
    }
    return null;
  };

  const availabilityKey = `${templateChannel}|${probeChannels.map((entry) => `${entry.channel}:${entry.configured}:${entry.recipient_count}`).join("|")}`;
  useEffect(() => {
    if (!probe.data || !audienceValid) {
      return;
    }
    setSelectedChannels((previous) => {
      const next = previous.filter((channel) => {
        const entry = probeChannels.find((item) => item.channel === channel);
        const compatible = templateChannel === "*" || templateChannel === channel;
        return compatible && entry !== undefined && entry.configured && entry.recipient_count > 0;
      });
      return next.length === previous.length ? previous : next;
    });
  }, [availabilityKey, probeChannels, templateChannel, probe.data, audienceValid]);

  const effectiveChannels = selectedChannels.filter((channel) => compatibility(channel) && reachable(channel));
  const selectedTemplate = templates.data?.find((entry) => entry.name === templateName);
  const effectiveVariables = mergeTemplateVariables(templateBaseVariables, templatePaths, variableValues);
  const sourceTitle = source === "saved" ? templateTitle : title;
  const sourceBody = source === "saved" ? templateBody : body;
  const sourceImage = source === "saved" ? templateImage : imageUrl;
  const sample = {
    ...effectiveVariables,
    subscriber: { first_name: "Ada", last_name: "Lovelace", email: "ada@example.com", external_id: "user_123" },
  };
  const previewTitle = renderTemplateString(sourceTitle, sample);
  const previewBody = renderTemplateString(sourceBody, sample);

  let dataPayload: Record<string, unknown> = {};
  let dataPayloadError: string | null = null;
  if (source === "write") {
    try {
      dataPayload = parseJsonObject(dataPayloadText);
    } catch {
      dataPayloadError = "App data must be a JSON object.";
    }
  }

  const messageValid = source === "saved" ? templateName !== "" : body.trim() !== "" || title.trim() !== "";
  const audienceReady = audience === "subscriber" ? externalID.trim() !== "" : audience === "topic" ? topicSlug !== "" : true;
  const canReview = canSend && audienceReady && effectiveChannels.length > 0 && messageValid && dataPayloadError === null;

  const reviewChannels = effectiveChannels.length > 0 ? effectiveChannels : allChannels;
  const reviewBody = useMemo(() => {
    if (audience === "subscriber") {
      return { audience: { type: audience, subscriber_external_id: externalID.trim() }, channels: reviewChannels };
    }
    if (audience === "topic") {
      return { audience: { type: audience, topic_slug: topicSlug }, channels: reviewChannels };
    }
    return { audience: { type: audience }, channels: reviewChannels };
  }, [audience, externalID, topicSlug, reviewChannels.join("|")]);
  const reviewPreview = useQuery({
    queryKey: ["send-review", slug, step === "review" ? audienceSignature(audience, externalID, topicSlug) : "", reviewChannels.join("|")],
    queryFn: () => previewSend(slug, reviewBody),
    enabled: step === "review" && audienceValid && effectiveChannels.length > 0,
  });

  const smsSelected = effectiveChannels.includes("sms");
  const smsReach = smsSelected ? reviewPreview.data?.channels?.find((entry) => entry.channel === "sms")?.recipient_count ?? 0 : 0;
  const fallbackSMSReach =
    !smsSelected && fallbackToSMS && effectiveChannels.includes("push")
      ? probe.data?.channels?.find((entry) => entry.channel === "sms")?.recipient_count ?? 0
      : 0;
  const everyoneConfirmed = audience !== "all" || confirmSlug.trim() === slug;
  const canSubmit = step === "review" && canReview && everyoneConfirmed && idempotencyKey !== null && !dataPayloadError;

  function markDirty() {
    setIdempotencyKey(null);
    setError(null);
    if (step !== "compose") {
      setStep("compose");
    }
  }

  function selectTemplate(name: string) {
    const template = templates.data?.find((entry) => entry.name === name);
    const content = template?.content ?? {};
    const nextTitle = typeof content["title"] === "string" ? content["title"] : "";
    const nextBody = typeof content["body"] === "string" ? content["body"] : "";
    const variables = template?.variables ?? {};
    setTemplateName(name);
    setTemplateTitle(nextTitle);
    setTemplateBody(nextBody);
    setTemplateImage(typeof content["image_url"] === "string" ? content["image_url"] : "");
    setTemplateBaseVariables(variables);
    setTemplatePaths(templateVariablePaths([nextTitle, nextBody]));
    setVariableValues(flattenTemplateVariables(variables));
    markDirty();
  }

  function buildContent(): SendContentBody | null {
    if (source === "saved") {
      return null;
    }
    const content: SendContentBody = {};
    if (title.trim() !== "") {
      content.title = title;
    }
    if (body.trim() !== "") {
      content.body = body;
    }
    if (imageUrl.trim() !== "") {
      content.image_url = imageUrl.trim();
    }
    if (Object.keys(dataPayload).length > 0) {
      content.data_payload = dataPayload;
    }
    return content;
  }

  function inAppOverrides(): SendBody["in_app"] | undefined {
    if (!effectiveChannels.includes("in_app")) {
      return undefined;
    }
    const overrides: NonNullable<SendBody["in_app"]> = {};
    if (category.trim() !== "") {
      overrides.category = category.trim();
    }
    if (actionURL.trim() !== "") {
      overrides.action_url = actionURL.trim();
    }
    if (expiresAt !== "") {
      const parsed = new Date(expiresAt);
      if (!Number.isNaN(parsed.getTime())) {
        overrides.expires_at = parsed.toISOString();
      }
    }
    return Object.keys(overrides).length > 0 ? overrides : undefined;
  }

  function buildSendBody(): SendBody {
    const common: SendBody = {
      channels: effectiveChannels,
      priority,
      fallback_to_sms: effectiveChannels.includes("push") ? fallbackToSMS : false,
      in_app: inAppOverrides(),
    };
    if (source === "saved") {
      common.template_name = templateName;
      common.template_variables = effectiveVariables;
    } else {
      const content = buildContent();
      if (content) {
        common.content = content;
      }
    }
    if (audience === "subscriber") {
      common.subscriber_external_id = externalID.trim();
    }
    return common;
  }

  const send = useMutation({
    mutationFn: async (): Promise<SendResult> => {
      const key = idempotencyKey ?? newIdempotencyKey();
      if (idempotencyKey === null) {
        setIdempotencyKey(key);
      }
      const requestBody = buildSendBody();
      if (audience === "subscriber") {
        return { kind: "subscriber", notification: await sendSubscriberNotification(slug, requestBody, key) };
      }
      if (audience === "topic") {
        return { kind: "topic", result: await sendTopicNotification(slug, topicSlug, requestBody, key) };
      }
      const { subscriber_external_id: _unused, ...broadcastBody } = requestBody;
      return { kind: "broadcast", broadcast: await createAdminBroadcast(slug, { ...broadcastBody, audience: { type: "all" } }, key) };
    },
    onSuccess: (sent) => {
      setResult(sent);
      setStep("result");
      setError(null);
    },
    onError: (caught) => setError(errorMessage(caught)),
  });

  function startReview() {
    if (idempotencyKey === null) {
      setIdempotencyKey(newIdempotencyKey());
    }
    setError(null);
    setStep("review");
  }

  function sendAnother() {
    setStep("compose");
    setResult(null);
    setIdempotencyKey(null);
    setConfirmSlug("");
    setError(null);
  }

  const subscriberResultID = result?.kind === "subscriber" ? result.notification.id : null;
  const notificationResult = useQuery({
    queryKey: ["send-result-notification", slug, subscriberResultID ?? ""],
    queryFn: () => getAdminNotification(slug, subscriberResultID ?? ""),
    enabled: subscriberResultID !== null,
    refetchInterval: (query) => (isTerminalNotification(query.state.data?.status) ? false : 1500),
  });

  const topicBatchID = result?.kind === "topic" && result.result.subscriber_count > 0 ? result.result.batch_id : null;
  const batchResult = useQuery({
    queryKey: ["send-result-batch", slug, topicBatchID ?? ""],
    queryFn: () => getNotificationBatch(slug, topicBatchID ?? ""),
    enabled: topicBatchID !== null,
    refetchInterval: (query) => {
      const data = query.state.data;
      if (!data) {
        return 1500;
      }
      const pending = (data.status_counts["scheduled"] ?? 0) + (data.status_counts["pending"] ?? 0) + (data.status_counts["processing"] ?? 0);
      return pending === 0 ? false : 1500;
    },
  });

  const broadcastResultID = result?.kind === "broadcast" ? result.broadcast.id : null;
  const broadcastResult = useQuery({
    queryKey: ["send-result-broadcast", slug, broadcastResultID ?? ""],
    queryFn: () => getAdminBroadcast(slug, broadcastResultID ?? ""),
    enabled: broadcastResultID !== null,
    refetchInterval: (query) => (isTerminalBroadcast(query.state.data?.status) ? false : 1500),
  });
  const currentBroadcast = broadcastResult.data ?? (result?.kind === "broadcast" ? result.broadcast : undefined);
  const broadcastFanOutTerminal = currentBroadcast ? isTerminalBroadcast(currentBroadcast.status) : false;
  const broadcastBatchResult = useQuery({
    queryKey: ["send-result-broadcast-batch", slug, broadcastResultID ?? ""],
    queryFn: () => getNotificationBatch(slug, broadcastResultID ?? ""),
    enabled: broadcastResultID !== null && broadcastFanOutTerminal && (currentBroadcast?.notifications_created ?? 0) > 0,
    refetchInterval: (query) => {
      const data = query.state.data;
      if (!data) {
        return 1500;
      }
      const pending = (data.status_counts["scheduled"] ?? 0) + (data.status_counts["pending"] ?? 0) + (data.status_counts["processing"] ?? 0);
      return pending === 0 ? false : 1500;
    },
  });

  if (!canSend) {
    return <MutedText>This key cannot send messages.</MutedText>;
  }

  if (step === "result" && result) {
    return (
      <SendResultView
        slug={slug}
        result={result}
        notification={notificationResult.data}
        batch={batchResult.data}
        broadcast={broadcastResult.data}
        broadcastBatch={broadcastBatchResult.data}
        onSendAnother={sendAnother}
      />
    );
  }

  if (step === "review") {
    const audienceCount = reviewPreview.data?.audience_count ?? 0;
    return (
      <div className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <PanelTitle>Review the send</PanelTitle>
            <MutedText className="mt-1">Check the audience and the message once more. Sending starts the real delivery.</MutedText>
          </div>
          <Button onClick={() => setStep("compose")}>Back to edit</Button>
        </div>
        <ErrorBanner message={error} />
        {reviewPreview.error ? <ErrorBanner message={errorMessage(reviewPreview.error)} /> : null}
        <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
          <Card className="space-y-4 p-4">
            <div>
              <div className="text-[13px] font-[530] leading-5 text-foreground">Audience</div>
              <p className="mt-1 text-[13px] leading-5 text-muted-foreground">
                {audience === "subscriber" ? `One person: ${externalID.trim()}` : audience === "topic" ? `Topic: ${topicSlug}` : "Everyone in this project"}
              </p>
            </div>
            <div>
              <div className="text-[13px] font-[530] leading-5 text-foreground">Reach</div>
              <p className="mt-1 text-[13px] leading-5 text-muted-foreground">Creates {audienceCount} notification{audienceCount === 1 ? "" : "s"}.</p>
              <ul className="mt-2 space-y-1 text-[13px] leading-5 text-foreground-secondary">
                {(reviewPreview.data?.channels ?? []).map((entry) => (
                  <li key={entry.channel}>
                    {channelLabels[entry.channel]}: {entry.recipient_count} recipient{entry.recipient_count === 1 ? "" : "s"}
                  </li>
                ))}
              </ul>
            </div>
            {smsReach > 0 ? (
              <div className="rounded-md bg-[#f5c451]/10 px-3 py-2 text-[13px] leading-5 text-[#f5c451] ring-1 ring-[#f5c451]/25">
                This sends {smsReach} text message{smsReach === 1 ? "" : "s"}. Text messages cost money.
              </div>
            ) : null}
            {fallbackSMSReach > 0 ? (
              <div className="rounded-md bg-[#f5c451]/10 px-3 py-2 text-[13px] leading-5 text-[#f5c451] ring-1 ring-[#f5c451]/25">
                If push fails, this can send up to {fallbackSMSReach} text message{fallbackSMSReach === 1 ? "" : "s"}. Text messages cost money.
              </div>
            ) : null}
            {audience === "all" ? (
              <Field label={`Type ${slug} to confirm`} hint="Everyone is the largest audience. Typing the project short name prevents a wrong click.">
                <TextInput value={confirmSlug} onChange={(event) => setConfirmSlug(event.target.value)} className="font-mono" />
              </Field>
            ) : null}
            <div className="flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-4">
              <Button variant="primary" disabled={!canSubmit || send.isPending} onClick={() => send.mutate()}>
                {send.isPending ? "Sending..." : "Send now"}
              </Button>
              <MutedText className="text-xs">Messages go out immediately.</MutedText>
            </div>
          </Card>
          <div className="rounded-md bg-[#1b1b1b] p-4 ring-1 ring-white/[0.06]">
            <div className="text-[12px] font-[530] leading-4 text-faint">Preview</div>
            <div className="mt-3">
              <MessagePreview message={{ appName: projectName, title: previewTitle, body: previewBody, imageUrl: sourceImage }} channel={templateChannel} />
            </div>
          </div>
        </div>
      </div>
    );
  }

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

function SendResultView({
  slug,
  result,
  notification,
  batch,
  broadcast,
  broadcastBatch,
  onSendAnother,
}: {
  slug: string;
  result: SendResult;
  notification: AdminNotificationDetail | undefined;
  batch: NotificationBatch | undefined;
  broadcast: AdminBroadcast | undefined;
  broadcastBatch: NotificationBatch | undefined;
  onSendAnother: () => void;
}) {
  let created = 0;
  let queued = 0;
  let delivered = 0;
  let failed = 0;
  let batchID: string | null = null;
  let headline = "";
  let detail = "";
  let fanOutTerminal = false;

  if (result.kind === "subscriber") {
    const current = notification;
    headline = `Message sent to ${result.notification.subscriber_external_id}`;
    detail = current ? `Status: ${current.status}` : "The message is queued.";
    created = 1;
    queued = current && (current.status === "pending" || current.status === "processing" || current.status === "scheduled") ? 1 : 0;
    delivered = current?.status === "completed" ? 1 : 0;
    failed = current?.status === "failed" ? 1 : 0;
    batchID = result.notification.batch_id;
  } else if (result.kind === "topic") {
    headline = `Message sent to topic ${result.result.topic_slug}`;
    if (result.result.subscriber_count === 0) {
      detail = "No one follows this topic, so no message was created.";
      created = 0;
    } else if (batch) {
      created = batch.total;
      queued = (batch.status_counts["scheduled"] ?? 0) + (batch.status_counts["pending"] ?? 0) + (batch.status_counts["processing"] ?? 0);
      delivered = batch.status_counts["completed"] ?? 0;
      failed = batch.status_counts["failed"] ?? 0;
      detail = queued === 0 ? "Delivery has finished." : "Deliveries are in progress.";
      batchID = result.result.batch_id;
    } else {
      created = result.result.subscriber_count;
      queued = created;
      detail = "The messages are queued.";
      batchID = result.result.batch_id;
    }
  } else {
    const current = broadcast ?? result.broadcast;
    headline = "Message sent to everyone";
    batchID = current.id;
    fanOutTerminal = isTerminalBroadcast(current.status);
    if (broadcastBatch) {
      created = broadcastBatch.total;
      queued = (broadcastBatch.status_counts["scheduled"] ?? 0) + (broadcastBatch.status_counts["pending"] ?? 0) + (broadcastBatch.status_counts["processing"] ?? 0);
      delivered = broadcastBatch.status_counts["completed"] ?? 0;
      failed = broadcastBatch.status_counts["failed"] ?? 0;
      detail = queued === 0 ? "Delivery has finished." : "Deliveries are in progress.";
    } else if (fanOutTerminal) {
      created = current.notifications_created;
      queued = created;
      detail = "Fan-out has finished. Loading delivery results.";
    } else {
      created = current.notifications_created;
      queued = Math.max(current.subscriber_count - current.notifications_created, 0);
      detail = `Fan-out in progress: created ${current.notifications_created} of ${current.subscriber_count}.`;
    }
  }

  const terminal =
    result.kind === "subscriber"
      ? isTerminalNotification(notification?.status)
      : result.kind === "topic"
        ? queued === 0
        : fanOutTerminal && (created === 0 || (broadcastBatch !== undefined && queued === 0));
  const showActivityLink = batchID !== null && created > 0;

  return (
    <div className="space-y-4">
      <div>
        <PanelTitle>{headline}</PanelTitle>
        <MutedText className="mt-1">{detail}</MutedText>
      </div>
      <Card className="p-5">
        <div className="grid gap-4 sm:grid-cols-4">
          <ResultStat label="Created" value={created} />
          <ResultStat label="Queued" value={queued} />
          <ResultStat label="Delivered" value={delivered} />
          <ResultStat label="Failed" value={failed} />
        </div>
        <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-4">
          <Badge tone={terminal ? (failed > 0 ? "amber" : "green") : "neutral"}>{terminal ? "Finished" : "In progress"}</Badge>
          {showActivityLink ? (
            <Link
              to={`/projects/${encodeURIComponent(slug)}?tab=activity&batch_id=${encodeURIComponent(batchID ?? "")}`}
              className="inline-flex h-7 items-center rounded-md bg-white/[0.06] px-3 text-[13px] font-[530] text-foreground ring-1 ring-white/[0.14] transition-colors duration-[85ms] ease-out hover:bg-white/[0.09]"
            >
              See this send in Activity
            </Link>
          ) : null}
          <Button onClick={onSendAnother} className="ml-auto">
            Send another
          </Button>
        </div>
      </Card>
    </div>
  );
}

function ResultStat({ label, value }: { label: string; value: number }) {
  return (
    <div>
      <div className="text-[12px] font-[530] leading-4 text-faint">{label}</div>
      <div className="mt-1 text-[21px] font-[530] leading-6 tabular-nums text-foreground">{value}</div>
    </div>
  );
}
