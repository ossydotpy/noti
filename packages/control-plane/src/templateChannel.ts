import { humanizeName } from "./render";

export type TemplateChannel = "*" | "push" | "sms" | "in_app";
export type PreviewChannel = "push" | "sms" | "in_app";

interface TemplateChannelChoice {
  value: TemplateChannel;
  label: string;
  caption: string;
}

export const templateChannelChoices: TemplateChannelChoice[] = [
  { value: "push", label: "Push", caption: "A lock screen alert from your app" },
  { value: "sms", label: "Text", caption: "A regular SMS on their phone" },
  { value: "in_app", label: "In-app", caption: "A message in your app's notification feed" },
  { value: "*", label: "All", caption: "The same words in every place" },
];

export const previewChannelOptions: { value: PreviewChannel; label: string; ariaLabel: string }[] = [
  { value: "push", label: "Push", ariaLabel: "Push preview" },
  { value: "sms", label: "Text", ariaLabel: "Text preview" },
  { value: "in_app", label: "In-app", ariaLabel: "In-app preview" },
];

export const channelShortLabels: Record<Exclude<TemplateChannel, "*">, string> = {
  push: "Push",
  sms: "Text message",
  in_app: "In-app",
};

export const channelPurposes: Record<Exclude<TemplateChannel, "*">, string> = {
  push: "push notifications",
  sms: "text messages",
  in_app: "in-app messages",
};

export function channelShortLabel(channel: string): string {
  return (channelShortLabels as Record<string, string>)[channel] ?? humanizeName(channel);
}

export function channelFrom(value: string): TemplateChannel {
  return value === "push" || value === "sms" || value === "in_app" ? value : "*";
}

export function channelBadgeLabel(channel: TemplateChannel): string {
  return channel === "*" ? "All channels" : channelShortLabels[channel];
}

export function previewChannelsFor(channel: TemplateChannel): PreviewChannel[] {
  return channel === "*" ? ["push", "sms", "in_app"] : [channel];
}
