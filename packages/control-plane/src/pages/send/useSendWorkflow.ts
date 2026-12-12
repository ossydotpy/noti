import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { useDeferredValue, useEffect, useMemo, useState } from "react";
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
  type SendBody,
  type SendChannel,
  type SendContentBody,
} from "../../api/client";
import { errorMessage } from "../../components/ui";
import { parseJsonObject, renderTemplateString } from "../../render";
import { channelFrom, type TemplateChannel } from "../../templateChannel";
import { flattenTemplateVariables, mergeTemplateVariables, templateVariablePaths } from "../../templateVariables";
import { audienceSignature, buildPreviewBody } from "./audience";
import { allChannels, isTerminalBroadcast, isTerminalNotification, type Audience, type MessageSource, type SendResult, type Step } from "./types";

function newIdempotencyKey(): string {
  return crypto.randomUUID();
}

export function useSendWorkflow({ slug, canSend }: { slug: string; canSend: boolean }) {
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
  const deferredExternalID = useDeferredValue(externalID);
  const deferredAudienceValid =
    audience === "all" || (audience === "subscriber" ? deferredExternalID.trim() !== "" : topicSlug !== "");
  const probeBody = useMemo(
    () => buildPreviewBody(audience, deferredExternalID, topicSlug, allChannels),
    [audience, deferredExternalID, topicSlug],
  );
  const probe = useQuery({
    queryKey: ["send-probe", slug, audienceSignature(audience, deferredExternalID, topicSlug)],
    queryFn: () => previewSend(slug, probeBody),
    enabled: deferredAudienceValid,
    placeholderData: keepPreviousData,
  });

  const probeChannels = probe.data?.channels ?? [];
  const compatibility = (channel: SendChannel): boolean => templateChannel === "*" || templateChannel === channel;
  const reachable = (channel: SendChannel): boolean => {
    const entry = probeChannels.find((item) => item.channel === channel);
    return entry !== undefined && entry.configured && entry.recipient_count > 0;
  };
  const channelReason = (channel: SendChannel): string | null => {
    if (!compatibility(channel)) {
      const purpose: Record<string, string> = { push: "push notifications", sms: "text messages", in_app: "in-app messages" };
      return `This message is for ${purpose[templateChannel] ?? "another channel"}.`;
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
  const reviewBody = useMemo(() => buildPreviewBody(audience, externalID, topicSlug, reviewChannels), [audience, externalID, topicSlug, reviewChannels.join("|")]);
  const reviewPreview = useQuery({
    queryKey: ["send-review", slug, step === "review" ? audienceSignature(audience, externalID, topicSlug) : "", reviewChannels.join("|")],
    queryFn: () => previewSend(slug, reviewBody),
    enabled: step === "review" && audienceValid && effectiveChannels.length > 0,
  });
  const audienceCount = reviewPreview.data?.audience_count ?? 0;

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

  return {
    step,
    setStep,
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
    reviewPreview,
    audienceCount,
    smsReach,
    fallbackSMSReach,
    canSubmit,
    markDirty,
    selectTemplate,
    startReview,
    send,
    sendAnother,
    result,
    notificationResult,
    batchResult,
    broadcastResult,
    broadcastBatchResult,
  };
}

export type SendWorkflow = ReturnType<typeof useSendWorkflow>;
