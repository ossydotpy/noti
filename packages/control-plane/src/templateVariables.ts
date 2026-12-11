const placeholderPattern = /{{\s*([^{}]+?)\s*}}/g;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function segmentsOf(path: string): string[] {
  return path.split(".").map((segment) => segment.trim()).filter((segment) => segment !== "");
}

export function templateVariablePaths(inputs: string[]): string[] {
  const seen = new Set<string>();
  const paths: string[] = [];
  for (const input of inputs) {
    for (const match of input.matchAll(placeholderPattern)) {
      const segments = segmentsOf(match[1]);
      if (segments.length === 0 || segments[0] === "subscriber") {
        continue;
      }
      const path = segments.join(".");
      if (!seen.has(path)) {
        seen.add(path);
        paths.push(path);
      }
    }
  }
  return paths;
}

export function templateVariableLabel(path: string): string {
  const words = segmentsOf(path).join(" ").replaceAll("_", " ").replaceAll("-", " ").trim();
  return words === "" ? path : words.charAt(0).toUpperCase() + words.slice(1);
}

export function flattenTemplateVariables(source: Record<string, unknown>): Record<string, string> {
  const flat: Record<string, string> = {};
  function walk(value: unknown, prefix: string) {
    if (typeof value === "string") {
      flat[prefix] = value;
      return;
    }
    if (typeof value === "number" || typeof value === "boolean") {
      flat[prefix] = String(value);
      return;
    }
    if (isRecord(value)) {
      for (const [key, nested] of Object.entries(value)) {
        walk(nested, prefix === "" ? key : `${prefix}.${key}`);
      }
    }
  }
  walk(source, "");
  return flat;
}

function readPath(source: Record<string, unknown>, segments: string[]): unknown {
  let current: unknown = source;
  for (const segment of segments) {
    if (!isRecord(current) || !(segment in current)) {
      return undefined;
    }
    current = current[segment];
  }
  return current;
}

function writePath(target: Record<string, unknown>, segments: string[], value: string) {
  let current = target;
  for (const segment of segments.slice(0, -1)) {
    const next = current[segment];
    if (isRecord(next)) {
      current = next;
      continue;
    }
    const created: Record<string, unknown> = {};
    current[segment] = created;
    current = created;
  }
  current[segments[segments.length - 1]] = value;
}

function removePath(target: Record<string, unknown>, segments: string[]) {
  const chain: Record<string, unknown>[] = [target];
  let current = target;
  for (const segment of segments.slice(0, -1)) {
    const next = current[segment];
    if (!isRecord(next)) {
      return;
    }
    current = next;
    chain.push(current);
  }
  delete current[segments[segments.length - 1]];
  for (let index = chain.length - 1; index > 0; index--) {
    if (Object.keys(chain[index]).length > 0) {
      return;
    }
    delete chain[index - 1][segments[index - 1]];
  }
}

export function removeTemplateVariables(source: Record<string, unknown>, paths: string[]): Record<string, unknown> {
  const result = structuredClone(source);
  for (const path of paths) {
    const segments = segmentsOf(path);
    if (segments.length > 0) {
      removePath(result, segments);
    }
  }
  return result;
}

export function mergeTemplateVariables(base: Record<string, unknown>, paths: string[], values: Record<string, string>): Record<string, unknown> {
  const merged = structuredClone(base);
  for (const path of paths) {
    const segments = segmentsOf(path);
    if (segments.length === 0) {
      continue;
    }
    const raw = values[path];
    if (raw === undefined) {
      continue;
    }
    const value = raw.trim();
    if (value === "") {
      removePath(merged, segments);
      continue;
    }
    if (String(readPath(base, segments)) === value) {
      continue;
    }
    writePath(merged, segments, value);
  }
  return merged;
}
