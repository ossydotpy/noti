function resolvePath(expression: string, variables: Record<string, unknown>): string {
  const segments = expression.trim().split(".").map((segment) => segment.trim()).filter((segment) => segment !== "");
  if (segments.length === 0) {
    return "";
  }
  let current: unknown = variables;
  for (const segment of segments) {
    if (typeof current !== "object" || current === null) {
      return "";
    }
    current = (current as Record<string, unknown>)[segment];
    if (current === undefined) {
      return "";
    }
  }
  if (current === null) {
    return "";
  }
  if (typeof current === "string" || typeof current === "number" || typeof current === "boolean") {
    return String(current);
  }
  return "";
}

export function renderTemplateString(input: string, variables: Record<string, unknown>): string {
  let result = "";
  let rest = input;
  for (;;) {
    const open = rest.indexOf("{{");
    if (open < 0) {
      result += rest;
      break;
    }
    result += rest.slice(0, open);
    const after = rest.slice(open + 2);
    const close = after.indexOf("}}");
    if (close < 0) {
      result += rest.slice(open);
      break;
    }
    result += resolvePath(after.slice(0, close), variables);
    rest = after.slice(close + 2);
  }
  return result;
}

export function parseJsonObject(text: string): Record<string, unknown> {
  const trimmed = text.trim();
  if (trimmed === "") {
    return {};
  }
  const parsed: unknown = JSON.parse(trimmed);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error("expected a JSON object");
  }
  return parsed as Record<string, unknown>;
}

export function stringifyJson(value: unknown): string {
  return JSON.stringify(value ?? {}, null, 2);
}

export function channelLabel(channel: string): string {
  if (channel === "push") {
    return "Push notifications";
  }
  if (channel === "sms") {
    return "Text messages (SMS)";
  }
  if (channel === "in_app") {
    return "In-app messages";
  }
  return humanizeName(channel);
}

export const channelOrder = ["push", "sms", "in_app"];

export function groupByChannel<T>(items: readonly T[], channelOf: (item: T) => string): { channel: string; items: T[] }[] {
  const known = [...channelOrder, ...[...new Set(items.map(channelOf))].filter((channel) => !channelOrder.includes(channel as (typeof channelOrder)[number])).sort()];
  return known
    .map((channel) => ({ channel, items: items.filter((item) => channelOf(item) === channel) }))
    .filter((group) => group.items.length > 0);
}

export function humanizeName(name: string): string {
  const spaced = name.replaceAll("_", " ");
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

export interface ProviderConfigProperty {
  type?: string;
  default?: unknown;
}

export interface ProviderConfigSchema {
  properties: Record<string, ProviderConfigProperty>;
  required: string[];
}

export function parseProviderConfigSchema(value: unknown): ProviderConfigSchema {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return { properties: {}, required: [] };
  }
  const document = value as Record<string, unknown>;
  const properties: Record<string, ProviderConfigProperty> = {};
  const sourceProperties = document["properties"];
  if (typeof sourceProperties === "object" && sourceProperties !== null && !Array.isArray(sourceProperties)) {
    for (const [key, property] of Object.entries(sourceProperties as Record<string, unknown>)) {
      if (typeof property !== "object" || property === null || Array.isArray(property)) {
        continue;
      }
      const definition = property as Record<string, unknown>;
      const parsed: ProviderConfigProperty = {};
      if (typeof definition["type"] === "string") {
        parsed.type = definition["type"];
      }
      if (definition["default"] !== undefined) {
        parsed.default = definition["default"];
      }
      properties[key] = parsed;
    }
  }
  const required = Array.isArray(document["required"])
    ? document["required"].filter((entry): entry is string => typeof entry === "string")
    : [];
  return { properties, required };
}

export function providerConfigFormValues(schema: ProviderConfigSchema, config: unknown): Record<string, string | boolean> {
  const source = typeof config === "object" && config !== null && !Array.isArray(config) ? (config as Record<string, unknown>) : {};
  const values: Record<string, string | boolean> = {};
  for (const [key, property] of Object.entries(schema.properties)) {
    const raw = source[key];
    if (property.type === "boolean") {
      values[key] = typeof raw === "boolean" ? raw : property.default === true;
      continue;
    }
    if (typeof raw === "string") {
      values[key] = raw;
      continue;
    }
    if (typeof raw === "number") {
      values[key] = String(raw);
      continue;
    }
    values[key] = typeof property.default === "string" ? property.default : "";
  }
  return values;
}

export function providerConfigPayload(schema: ProviderConfigSchema, values: Record<string, string | boolean>): Record<string, unknown> {
  const config: Record<string, unknown> = {};
  for (const [key, property] of Object.entries(schema.properties)) {
    const value = values[key];
    if (property.type === "boolean") {
      config[key] = value === true;
      continue;
    }
    if (typeof value === "string" && value.trim() !== "") {
      config[key] = value.trim();
    }
  }
  return config;
}
