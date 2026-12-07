import { dump } from "js-yaml";
import { mkdir, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const base = (process.env.NOTI_BASE_URL || "http://127.0.0.1:8080").replace(/\/+$/, "");
const scriptDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(scriptDir, "../..");
const target = join(repoRoot, "packages/openapi.yaml");

let response;
try {
  response = await fetch(`${base}/openapi.json`);
} catch (error) {
  console.error(`failed to fetch ${base}/openapi.json: ${error.message}`);
  process.exit(1);
}

if (!response.ok) {
  console.error(`failed to fetch ${base}/openapi.json: HTTP ${response.status}`);
  process.exit(1);
}

const spec = await response.json();
const yaml = dump(spec, { noRefs: true, lineWidth: 100, quotingType: "'" });
await mkdir(dirname(target), { recursive: true });
await writeFile(target, yaml, "utf8");
console.log(`wrote packages/openapi.yaml (${Object.keys(spec.paths ?? {}).length} paths)`);
