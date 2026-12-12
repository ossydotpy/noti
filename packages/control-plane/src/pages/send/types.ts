import type { AdminBroadcast, AdminNotification, AdminTopicsSendResult, SendChannel } from "../../api/client";
import { channelShortLabels } from "../../templateChannel";

export type Step = "compose" | "review" | "result";

export type Audience = "subscriber" | "topic" | "all";

export type MessageSource = "saved" | "write";

export type SendResult =
  | { kind: "subscriber"; notification: AdminNotification }
  | { kind: "topic"; result: AdminTopicsSendResult }
  | { kind: "broadcast"; broadcast: AdminBroadcast };

export const channelLabels: Record<SendChannel, string> = channelShortLabels;

export const allChannels: SendChannel[] = ["push", "sms", "in_app"];

export function isTerminalNotification(status: string | undefined): boolean {
  return status === "completed" || status === "failed";
}

export function isTerminalBroadcast(status: string | undefined): boolean {
  return status === "completed" || status === "failed" || status === "cancelled";
}
