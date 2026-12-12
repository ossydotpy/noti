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

const channelBadges: Record<TemplateChannel, string> = {
  push: "Push",
  sms: "Text",
  in_app: "In-app",
  "*": "All channels",
};

export function channelFrom(value: string): TemplateChannel {
  return value === "push" || value === "sms" || value === "in_app" ? value : "*";
}

export function channelLabel(channel: TemplateChannel): string {
  return channelBadges[channel];
}

export function previewChannelsFor(channel: TemplateChannel): PreviewChannel[] {
  return channel === "*" ? ["push", "sms", "in_app"] : [channel];
}
