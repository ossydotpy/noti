export type TemplateChannel = "*" | "push" | "sms";
export type PreviewChannel = "push" | "sms";

interface TemplateChannelChoice {
  value: TemplateChannel;
  label: string;
  caption: string;
}

export const templateChannelChoices: TemplateChannelChoice[] = [
  { value: "push", label: "Push", caption: "A lock screen alert from your app" },
  { value: "sms", label: "Text", caption: "A regular SMS on their phone" },
  { value: "*", label: "Both", caption: "The same words in both places" },
];

export const previewChannelOptions: { value: PreviewChannel; label: string }[] = [
  { value: "push", label: "Push preview" },
  { value: "sms", label: "Text preview" },
];

const channelBadges: Record<TemplateChannel, string> = {
  push: "Push",
  sms: "Text",
  "*": "Push + text",
};

export function channelFrom(value: string): TemplateChannel {
  return value === "push" || value === "sms" ? value : "*";
}

export function channelLabel(channel: TemplateChannel): string {
  return channelBadges[channel];
}

export function previewChannelsFor(channel: TemplateChannel): PreviewChannel[] {
  return channel === "*" ? ["push", "sms"] : [channel];
}
