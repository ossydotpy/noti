import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const srcDir = fileURLToPath(new URL("../src", import.meta.url));
const exemptFiles = new Set(["components/MessagePreview.tsx"]);

const banned = [
  ["hex colour", /#[0-9a-fA-F]{6}\b/],
  ["arbitrary text size", /\btext-\[\d+px\]/],
  ["arbitrary font weight", /\bfont-\[\d+\]/],
  ["arbitrary white alpha", /\bwhite\/\[/],
  ["white alpha", /\bwhite\/\d+\b/],
  ["arbitrary shadow", /\bshadow-\[/],
  ["arbitrary radius", /\brounded-\[/],
  ["arbitrary duration", /\bduration-\[/],
  ["arbitrary ease variable", /\bease-\[var\b/],
  ["arbitrary tracking", /\btracking-\[/],
  ["arbitrary leading", /\bleading-\[/],
  ["arbitrary pixel size", /\b(?:h|size)-\[\d+px\]/],
];

function tsxFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return tsxFiles(path);
    if (!entry.name.endsWith(".tsx") || entry.name.includes(".test.")) return [];
    return [path];
  });
}

let failures = 0;
for (const file of tsxFiles(srcDir)) {
  const rel = relative(srcDir, file);
  if (exemptFiles.has(rel)) continue;
  const lines = readFileSync(file, "utf8").split("\n");
  lines.forEach((line, index) => {
    for (const [label, pattern] of banned) {
      if (pattern.test(line)) {
        failures += 1;
        console.error(`${rel}:${index + 1}: ${label}: ${line.trim()}`);
      }
    }
  });
}

if (failures > 0) {
  console.error(`\n${failures} banned value(s). Use a token from src/index.css. Update the token, not the call site.`);
  process.exit(1);
}
console.log("check-tokens: no banned arbitrary values outside components/MessagePreview.tsx");
