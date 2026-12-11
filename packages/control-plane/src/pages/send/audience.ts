import type { SendAudience, SendChannel, SendPreviewBody } from "../../api/client";
import type { Audience } from "./types";

export function buildAudience(audience: Audience, externalID: string, topicSlug: string): SendAudience {
  if (audience === "subscriber") {
    return { type: audience, subscriber_external_id: externalID.trim() };
  }
  if (audience === "topic") {
    return { type: audience, topic_slug: topicSlug };
  }
  return { type: audience };
}

export function buildPreviewBody(audience: Audience, externalID: string, topicSlug: string, channels: SendChannel[]): SendPreviewBody {
  return { audience: buildAudience(audience, externalID, topicSlug), channels };
}

export function audienceSignature(audience: Audience, externalID: string, topicSlug: string): string {
  return `${audience}:${externalID.trim()}:${topicSlug}`;
}
