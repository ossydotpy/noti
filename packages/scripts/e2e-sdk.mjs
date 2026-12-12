import { execFile, execFileSync, spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { createServer as createHTTPServer } from "node:http";
import { createServer } from "node:net";
import { cp, mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { load } from "js-yaml";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(scriptDir, "../..");
const sdkDistUrl = new URL("../sdk-ts/dist/index.js", import.meta.url);
const clientDistUrl = new URL("../client-web/dist/index.js", import.meta.url);
const failures = [];
const tempDirs = [];
let serveChild = null;
let serveLog = "";
let containerName = "";
let workdir = "";
let binaryPath = "";
let baseUrl = "";
let serverEnv = {};
let apiKey = "";
let adminKey = "";
let adminCookie = "";
let adminCsrf = "";
let sent = null;
let session = null;

function sleep(ms) {
  return new Promise((resolveSleep) => {
    setTimeout(resolveSleep, ms);
  });
}

async function waitUntil(condition, timeoutMs, message) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await condition()) {
      return;
    }
    await sleep(100);
  }
  throw new Error(message);
}

async function waitEnabled(page, name) {
  const locator = page.getByRole("button", { name });
  await locator.waitFor();
  await waitUntil(() => locator.isEnabled(), 15000, `button ${name} did not become enabled`);
}

async function startExpoUpstream() {
  const requests = [];
  const server = createHTTPServer((request, response) => {
    let body = "";
    request.on("data", (chunk) => {
      body += chunk.toString();
    });
    request.on("end", () => {
      requests.push({ headers: request.headers, body });
      response.writeHead(200, { "Content-Type": "application/json" });
      response.end(JSON.stringify({ data: [{ status: "ok", id: `ticket-ui-${requests.length}` }] }));
    });
  });
  await new Promise((resolveListen) => server.listen(0, "127.0.0.1", resolveListen));
  const address = server.address();
  return {
    url: `http://127.0.0.1:${address.port}/send`,
    requests,
    close: () => new Promise((resolveClose) => server.close(resolveClose)),
  };
}

async function launchBrowser() {
  const { chromium } = await import("playwright");
  const candidates = [process.env.NOTI_E2E_CHROME_PATH, "/usr/bin/google-chrome", "/usr/bin/google-chrome-stable", "/usr/bin/chromium"].filter(
    (candidate) => typeof candidate === "string" && candidate !== "",
  );
  for (const candidate of candidates) {
    if (!existsSync(candidate)) {
      continue;
    }
    try {
      return await chromium.launch({ executablePath: candidate, args: ["--no-sandbox"] });
    } catch {
    }
  }
  return chromium.launch({ args: ["--no-sandbox"] });
}

function truncate(text) {
  return text.length > 2000 ? `${text.slice(0, 2000)}...` : text;
}

function describe(error) {
  if (error === null || error === undefined) {
    return "unknown error";
  }
  const parts = [];
  parts.push(error.message ? String(error.message) : String(error));
  const stdout = typeof error.stdout === "string" ? error.stdout.trim() : "";
  const stderr = typeof error.stderr === "string" ? error.stderr.trim() : "";
  if (stdout !== "") {
    parts.push(`stdout=${truncate(stdout)}`);
  }
  if (stderr !== "") {
    parts.push(`stderr=${truncate(stderr)}`);
  }
  return parts.join(" ").split("\n").join(" ");
}

function assert(condition, message) {
  if (!condition) {
    throw new Error(message);
  }
}

function assertEqual(actual, expected, label) {
  assert(actual === expected, `${label}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`);
}

async function step(name, run, fatal = false, successLabel = null) {
  try {
    const result = await run();
    console.log(`[e2e] ok ${successLabel ?? name}`);
    return result;
  } catch (error) {
    failures.push(name);
    console.log(`[e2e] FAIL ${name}: ${describe(error)}`);
    if (fatal) {
      const fatalError = new Error(name);
      fatalError.e2eFatal = true;
      throw fatalError;
    }
    return undefined;
  }
}

function execCapture(command, args, options) {
  return new Promise((resolveCapture) => {
    execFile(command, args, options, (error, stdout, stderr) => {
      const out = typeof stdout === "string" ? stdout : String(stdout ?? "");
      const errText = typeof stderr === "string" ? stderr : String(stderr ?? "");
      if (error === null) {
        resolveCapture({ code: 0, stdout: out, stderr: errText });
        return;
      }
      const code = typeof error.code === "number" ? error.code : 1;
      resolveCapture({ code, stdout: out, stderr: errText, error });
    });
  });
}

async function execOk(command, args, options) {
  const result = await execCapture(command, args, options);
  if (result.code !== 0) {
    const error = new Error(`${command} ${args.join(" ")} exited ${result.code}`);
    error.stdout = result.stdout;
    error.stderr = result.stderr;
    throw error;
  }
  return result;
}

function findFreePort() {
  return new Promise((resolvePort, rejectPort) => {
    const server = createServer();
    server.once("error", rejectPort);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      const port = address !== null && typeof address === "object" ? address.port : 0;
      server.close(() => resolvePort(port));
    });
  });
}

function envPort(name) {
  const raw = process.env[name];
  if (raw === undefined || raw === "") {
    return null;
  }
  const port = Number(raw);
  assert(Number.isInteger(port) && port >= 1 && port <= 65535, `${name} is not a valid port: ${raw}`);
  return port;
}

function canonicalStringify(value) {
  if (value === null || value === undefined) {
    return "null";
  }
  if (Array.isArray(value)) {
    return `[${value.map((item) => canonicalStringify(item)).join(",")}]`;
  }
  if (typeof value === "object") {
    const keys = Object.keys(value).sort();
    return `{${keys.map((key) => `${JSON.stringify(key)}:${canonicalStringify(value[key])}`).join(",")}}`;
  }
  return JSON.stringify(value);
}

async function waitForExit(child, timeoutMs) {
  if (child.exitCode !== null) {
    return true;
  }
  const exitPromise = new Promise((resolveExit) => {
    child.once("exit", () => resolveExit(true));
  });
  const timeoutPromise = sleep(timeoutMs).then(() => false);
  return Promise.race([exitPromise, timeoutPromise]);
}

async function teardown() {
  const problems = [];
  if (serveChild !== null && serveChild.exitCode === null) {
    serveChild.kill("SIGTERM");
    const exited = await waitForExit(serveChild, 10000);
    if (!exited && serveChild.exitCode === null) {
      serveChild.kill("SIGKILL");
      await waitForExit(serveChild, 5000);
    }
  }
  if (containerName !== "") {
    const result = await execCapture("docker", ["rm", "-f", containerName], { cwd: repoRoot, encoding: "utf8" });
    if (result.code !== 0) {
      problems.push(`docker rm -f ${containerName} exited ${result.code}: ${result.stderr.trim()}`);
    }
  }
  await rm(join(repoRoot, "server/internal/adminui/dist/index.html"), { force: true });
  await rm(join(repoRoot, "server/internal/adminui/dist/assets"), { recursive: true, force: true });
  for (const dir of tempDirs) {
    try {
      await rm(dir, { recursive: true, force: true });
    } catch (error) {
      problems.push(describe(error));
    }
  }
  if (problems.length > 0) {
    failures.push("teardown");
    console.log(`[e2e] FAIL teardown: ${problems.join("; ")}`);
    return;
  }
  console.log("[e2e] teardown done");
}

async function main() {
  try {
    try {
      const ports = await step("free-port", async () => {
        let pgPort = envPort("NOTI_E2E_PG_PORT");
        let httpPort = envPort("NOTI_E2E_HTTP_PORT");
        if (pgPort === null) {
          pgPort = await findFreePort();
        }
        if (httpPort === null) {
          httpPort = await findFreePort();
        }
        assert(pgPort !== httpPort, `pg and http ports must differ, both are ${pgPort}`);
        return { pgPort, httpPort };
      }, true);
      const pgPort = ports.pgPort;
      const httpPort = ports.httpPort;

      await step("build-packages", async () => {
        execFileSync("pnpm", ["--filter", "noti-sdk", "build"], { cwd: repoRoot, stdio: "pipe", encoding: "utf8", timeout: 300000 });
        execFileSync("pnpm", ["--filter", "noti-client", "build"], { cwd: repoRoot, stdio: "pipe", encoding: "utf8", timeout: 300000 });
        execFileSync("pnpm", ["--filter", "control-plane", "build"], { cwd: repoRoot, stdio: "pipe", encoding: "utf8", timeout: 300000 });
      }, true);

      await step("build-go", async () => {
        const tmpRoot = await mkdtemp(join(tmpdir(), "noti-e2e-"));
        tempDirs.push(tmpRoot);
        binaryPath = join(tmpRoot, "noti-e2e");
        await cp(join(repoRoot, "packages/control-plane/dist"), join(repoRoot, "server/internal/adminui/dist"), { recursive: true });
        execFileSync("go", ["build", "-mod=vendor", "-o", binaryPath, "./cmd/noti"], { cwd: join(repoRoot, "server"), stdio: "pipe", encoding: "utf8", timeout: 600000 });
      }, true);

      await step("pg-start", async () => {
        containerName = `noti-e2e-pg-${process.pid}`;
        await execOk("docker", ["run", "-d", "--name", containerName, "-e", "POSTGRES_USER=noti", "-e", "POSTGRES_PASSWORD=noti", "-e", "POSTGRES_DB=noti", "-p", `127.0.0.1:${pgPort}:5432`, "postgres:16-alpine"], { cwd: repoRoot, encoding: "utf8" });
        const deadline = Date.now() + 60000;
        let ready = false;
        while (Date.now() < deadline) {
          const readyResult = await execCapture("docker", ["exec", containerName, "pg_isready", "-U", "noti"], { cwd: repoRoot, encoding: "utf8" });
          if (readyResult.code === 0) {
            ready = true;
            break;
          }
          await sleep(500);
        }
        if (!ready) {
          throw new Error("postgres did not become ready within 60s");
        }
        const queryDeadline = Date.now() + 60000;
        let queryResult = null;
        while (Date.now() < queryDeadline) {
          queryResult = await execCapture("docker", ["exec", containerName, "psql", "-U", "noti", "-d", "noti", "-tAc", "SELECT 1"], { cwd: repoRoot, encoding: "utf8" });
          if (queryResult.code === 0 && queryResult.stdout.trim() === "1") {
            return;
          }
          await sleep(500);
        }
        const detail = queryResult === null ? "no query result" : `code=${queryResult.code} stderr=${queryResult.stderr.trim()}`;
        throw new Error(`postgres did not answer SELECT 1 within 60s: ${detail}`);
      }, true);

      baseUrl = `http://127.0.0.1:${httpPort}`;
      serverEnv = {
        ...process.env,
        NOTI_DATABASE_URL: `postgres://noti:noti@127.0.0.1:${pgPort}/noti?sslmode=disable`,
        NOTI_ENV: "dev",
        NOTI_SAT_SECRET: "e2e-sat-secret",
        NOTI_HTTP_ADDR: `127.0.0.1:${httpPort}`,
        NOTI_E2E_EXPO_TOKEN: "e2e-expo-token",
      };

      await step("migrate", async () => {
        const result = await execOk(binaryPath, ["migrate"], { cwd: repoRoot, env: serverEnv, encoding: "utf8" });
        assert(result.stdout.includes("migrations applied"), `migrate stdout missing migrations applied: ${result.stdout.trim()}`);
      }, true);

      await step("init", async () => {
        workdir = await mkdtemp(join(tmpdir(), "noti-e2e-work-"));
        tempDirs.push(workdir);
        const result = await execOk(binaryPath, ["init", "--project-slug", "e2e", "--project-name", "E2E"], { cwd: workdir, env: serverEnv, encoding: "utf8" });
        const starter = join(workdir, "noti.yaml");
        const starterStat = await stat(starter);
        assert(starterStat.isFile(), `starter file is not a file: ${starter}`);
        const matches = result.stdout.split("\n").map((line) => line.trim()).filter((line) => line.startsWith("ns_live_"));
        assert(matches.length === 1, `expected exactly one ns_live_ line in init stdout, got ${matches.length}: ${result.stdout.trim()}`);
        apiKey = matches[0];
      }, true);

      await step("apply", async () => {
        const applyPath = join(workdir, "apply.yaml");
        await writeFile(applyPath, "projects:\n  - slug: e2e\n    name: E2E\n", "utf8");
        const result = await execOk(binaryPath, ["apply", "-f", "apply.yaml"], { cwd: workdir, env: serverEnv, encoding: "utf8" });
        const output = `${result.stdout}\n${result.stderr}`;
        assert(output.includes("project e2e: unchanged"), `apply output missing project e2e unchanged: ${output.trim()}`);
      });

      await step("topic-create", async () => {
        const topicResult = await execOk(binaryPath, ["topic", "create", "--project", "e2e", "--name", "Announcements", "--slug", "announcements"], { cwd: workdir, env: serverEnv, encoding: "utf8" });
        assert(topicResult.stdout.includes("created topic announcements"), `topic create output missing created topic announcements: ${topicResult.stdout.trim()}`);
      });

      await step("serve", async () => {
        serveChild = spawn(binaryPath, ["serve"], { cwd: workdir, env: serverEnv, stdio: ["ignore", "pipe", "pipe"] });
        const collect = (chunk) => {
          serveLog = `${serveLog}${chunk.toString()}`.slice(-8000);
        };
        serveChild.stdout.on("data", collect);
        serveChild.stderr.on("data", collect);
        const deadline = Date.now() + 30000;
        while (Date.now() < deadline) {
          if (serveChild.exitCode !== null) {
            throw new Error(`serve exited early with code ${serveChild.exitCode}: ${serveLog.trim()}`);
          }
          try {
            const response = await fetch(`${baseUrl}/healthz`);
            if (response.status === 200) {
              return;
            }
          } catch {
          }
          await sleep(250);
        }
        throw new Error(`serve did not answer healthz within 30s: ${serveLog.trim()}`);
      }, true);

      await step("drift-check", async () => {
        const response = await fetch(`${baseUrl}/openapi.json`);
        assert(response.status === 200, `GET openapi.json returned ${response.status}`);
        const activeSpec = await response.json();
        const pinnedSpec = load(await readFile(join(repoRoot, "packages/openapi.yaml"), "utf8"));
        if (canonicalStringify(activeSpec) === canonicalStringify(pinnedSpec)) {
          return;
        }
        const keys = [...new Set([...Object.keys(activeSpec ?? {}), ...Object.keys(pinnedSpec ?? {})])].sort();
        let differingKey = "unknown";
        for (const key of keys) {
          if (canonicalStringify(activeSpec?.[key]) !== canonicalStringify(pinnedSpec?.[key])) {
            differingKey = key;
            break;
          }
        }
        throw new Error(`parsed spec differs from pinned packages/openapi.yaml at first differing top-level key: ${differingKey}`);
      }, false, "drift-check parsed spec identical to pinned packages/openapi.yaml");

      await step("sdk-flow", async () => {
        const { Noti } = await import(sdkDistUrl);
        const noti = new Noti({ apiKey, baseUrl });
        const sub = await noti.subscribers.upsert({ externalId: "e2e-user", firstName: "E2E", email: "e2e@example.com" });
        assertEqual(sub.externalId, "e2e-user", "sdk subscriber externalId");
        assertEqual(sub.firstName, "E2E", "sdk subscriber firstName");
        const dev = await noti.devices.register({ subscriberExternalId: "e2e-user", platform: "web", pushToken: "ExponentPushToken[e2e-token]" });
        assertEqual(dev.pushToken, "ExponentPushToken[e2e-token]", "sdk device pushToken");
        sent = await noti.notifications.send({ subscriberExternalId: "e2e-user", channels: ["in_app"], content: { title: "Hello {{subscriber.first_name}}", body: "E2E body", dataPayload: { k: "v" } }, inApp: { category: "info" } });
        assert(typeof sent.id === "string" && sent.id.length > 0, `sdk sent id empty: ${JSON.stringify(sent.id)}`);
        let detail = null;
        const deadline = Date.now() + 30000;
        while (Date.now() < deadline) {
          detail = await noti.notifications.get(sent.id);
          if (detail.status === "completed") {
            break;
          }
          await sleep(250);
        }
        assert(detail !== null, "sdk notification detail was never fetched");
        assertEqual(detail.status, "completed", "sdk notification status");
        assertEqual(detail.deliverySummary.delivered, 1, "sdk deliverySummary delivered");
        assert(detail.deliveries.length === 1, `sdk deliveries length: expected 1, got ${detail.deliveries.length}`);
        assertEqual(detail.deliveries[0].status, "delivered", "sdk delivery status");
        assertEqual(detail.deliveries[0].channel, "in_app", "sdk delivery channel");
        assertEqual(detail.title, "Hello E2E", "sdk notification title");
        session = await noti.inApp.createSession({ subscriberExternalId: "e2e-user" });
        assert(session.accessToken.startsWith("ns_sat_"), `sdk session access token prefix wrong: ${session.accessToken.slice(0, 7)}`);
        assert(session.refreshToken.startsWith("ns_srt_"), `sdk session refresh token prefix wrong: ${session.refreshToken.slice(0, 7)}`);
      });

      await step("client-flow", async () => {
        assert(sent !== null && typeof sent.id === "string" && sent.id.length > 0, "client-flow requires a sent notification from sdk-flow");
        assert(session !== null, "client-flow requires a session from sdk-flow");
        const { NotiClient, MemoryTokenStorage } = await import(clientDistUrl);
        const storage = new MemoryTokenStorage();
        const client = await NotiClient.create({ baseUrl, storage });
        await client.setTokens({ accessToken: session.accessToken, refreshToken: session.refreshToken });
        const feed = await client.inApp.feed.list();
        assert(feed.data.length === 1, `client feed length: expected 1, got ${feed.data.length}`);
        assertEqual(feed.data[0].notificationId, sent.id, "client feed notificationId");
        assertEqual(feed.data[0].title, "Hello E2E", "client feed title");
        assertEqual(await client.inApp.unreadCount(), 1, "client unread count before read");
        const read = await client.inApp.markRead(feed.data[0].id);
        assert(read.readAt !== null && read.readAt !== undefined, `client markRead readAt was ${JSON.stringify(read.readAt)}`);
        assertEqual(await client.inApp.unreadCount(), 0, "client unread count after read");
        const sub1 = await client.topics.subscribe("announcements");
        assertEqual(sub1.alreadySubscribed, false, "client first subscribe alreadySubscribed");
        const sub2 = await client.topics.subscribe("announcements");
        assertEqual(sub2.alreadySubscribed, true, "client second subscribe alreadySubscribed");
        await client.topics.unsubscribe("announcements");
        let secondError = null;
        try {
          await client.topics.unsubscribe("announcements");
        } catch (error) {
          secondError = error;
        }
        assert(secondError !== null, "client second unsubscribe did not throw");
        assertEqual(secondError.code, "not_subscribed", "client second unsubscribe error code");
        const pair2 = await client.refresh();
        assert(pair2.accessToken !== session.accessToken, "client refresh did not rotate access token");
        assert(pair2.refreshToken !== session.refreshToken, "client refresh did not rotate refresh token");
        const reuseResponse = await fetch(`${baseUrl}/api/v1/in-app/sessions/refresh`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ refresh_token: session.refreshToken }) });
        const reuseBody = await reuseResponse.json().catch(() => null);
        assertEqual(reuseResponse.status, 401, "old refresh token reuse status");
        assertEqual(reuseBody?.code, "invalid_token", "old refresh token reuse code");
        const feed2 = await client.inApp.feed.list();
        assert(feed2.data.length >= 1, `client feed after refresh length: expected at least 1, got ${feed2.data.length}`);
      });


      await step("admin-flow", async () => {
        const created = await execOk(binaryPath, ["admin", "create", "--name", "e2e-admin", "--scope", "full"], { cwd: workdir, env: serverEnv, encoding: "utf8" });
        const adminMatches = created.stdout.split("\n").map((line) => line.trim()).filter((line) => line.startsWith("ns_admin_"));
        assert(adminMatches.length === 1, `expected exactly one ns_admin_ line in admin create stdout, got ${adminMatches.length}: ${created.stdout.trim()}`);
        adminKey = adminMatches[0];
        const indexResponse = await fetch(`${baseUrl}/admin`);
        assertEqual(indexResponse.status, 200, "GET /admin status");
        const indexBody = await indexResponse.text();
        assert(indexBody.includes("noti control plane"), `GET /admin body missing title: ${indexBody.slice(0, 200)}`);
        const spaResponse = await fetch(`${baseUrl}/admin/projects/e2e`);
        assertEqual(spaResponse.status, 200, "GET /admin/projects/e2e SPA fallback status");
        const unmatched = await fetch(`${baseUrl}/api/v1/admin/nope`, { headers: { Authorization: `Bearer ${adminKey}` } });
        assertEqual(unmatched.status, 404, "unmatched admin API status");
        const keyOnAdmin = await fetch(`${baseUrl}/api/v1/admin/projects`, { headers: { Authorization: `Bearer ${apiKey}` } });
        assertEqual(keyOnAdmin.status, 401, "project key on control plane status");
        const adminOnRuntime = await fetch(`${baseUrl}/api/v1/subscribers`, { headers: { Authorization: `Bearer ${adminKey}` } });
        assertEqual(adminOnRuntime.status, 401, "admin key on runtime API status");
        const loginResponse = await fetch(`${baseUrl}/api/v1/admin/session/login`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ api_key: adminKey }) });
        assertEqual(loginResponse.status, 200, "admin login status");
        const setCookie = loginResponse.headers.get("set-cookie") ?? "";
        assert(setCookie.includes("noti_admin_session="), `admin login missing session cookie: ${setCookie}`);
        assert(setCookie.includes("HttpOnly"), `admin login cookie missing HttpOnly: ${setCookie}`);
        adminCookie = setCookie.split(";")[0];
        const loginBody = await loginResponse.json();
        assertEqual(loginBody.scope, "full", "admin login scope");
        adminCsrf = loginBody.csrf_token;
        assert(typeof adminCsrf === "string" && adminCsrf.length > 0, `admin login csrf_token empty: ${JSON.stringify(loginBody)}`);
        const noCsrf = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/templates/welcome`, { method: "PUT", headers: { "Content-Type": "application/json", Cookie: adminCookie }, body: JSON.stringify({ channel: "*", content: { title: "Hi", body: "Hello {{user.name}}" } }) });
        assertEqual(noCsrf.status, 403, "cookie template put without CSRF status");
        const templateHeaders = { "Content-Type": "application/json", Cookie: adminCookie, "X-CSRF-Token": adminCsrf };
        const templateBody = JSON.stringify({ channel: "*", description: "E2E welcome", content: { title: "Hi", body: "Hello {{user.name}}" }, variables: { user: { name: "E2E" } } });
        const putResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/templates/welcome`, { method: "PUT", headers: templateHeaders, body: templateBody });
        assertEqual(putResponse.status, 201, "admin template create status");
        const putJson = await putResponse.json();
        assertEqual(putJson.version, 1, "admin template create version");
        const putAgain = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/templates/welcome`, { method: "PUT", headers: templateHeaders, body: templateBody });
        assertEqual(putAgain.status, 200, "admin template identical put status");
        const putAgainJson = await putAgain.json();
        assertEqual(putAgainJson.version, 1, "admin template identical put version");
        const sendResponse = await fetch(`${baseUrl}/api/v1/notifications/send`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${apiKey}` }, body: JSON.stringify({ subscriber_external_id: "e2e-user", channels: ["in_app"], template_name: "welcome", template_variables: { user: { name: "E2E" } }, in_app: { category: "info" } }) });
        assertEqual(sendResponse.status, 202, "send via control-plane template status");
        const sentJson = await sendResponse.json();
        let detail = null;
        const deadline = Date.now() + 30000;
        while (Date.now() < deadline) {
          const detailResponse = await fetch(`${baseUrl}/api/v1/notifications/${sentJson.id}`, { headers: { Authorization: `Bearer ${apiKey}` } });
          detail = await detailResponse.json();
          if (detail.status === "completed") {
            break;
          }
          await sleep(250);
        }
        assert(detail !== null, "admin-flow notification detail was never fetched");
        assertEqual(detail.status, "completed", "admin-flow notification status");
        assertEqual(detail.body, "Hello E2E", "admin-flow notification rendered body");
        const previewResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/send/preview`, { method: "POST", headers: templateHeaders, body: JSON.stringify({ audience: { type: "subscriber", subscriber_external_id: "e2e-user" }, channels: ["in_app"] }) });
        assertEqual(previewResponse.status, 200, "admin send preview status");
        const previewJson = await previewResponse.json();
        assertEqual(previewJson.audience_count, 1, "admin send preview audience count");
        const adminSendHeaders = { ...templateHeaders, "Idempotency-Key": "e2e-admin-send-1" };
        const adminSendBody = JSON.stringify({ subscriber_external_id: "e2e-user", channels: ["in_app"], content: { title: "Admin send", body: "From the control plane" } });
        const adminSendResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/notifications/send`, { method: "POST", headers: adminSendHeaders, body: adminSendBody });
        assertEqual(adminSendResponse.status, 202, "admin subscriber send status");
        const adminSendText = await adminSendResponse.text();
        const adminSent = JSON.parse(adminSendText);
        assertEqual(adminSent.admin_key_name, "e2e-admin", "admin subscriber send admin key name");
        assertEqual(adminSent.subscriber_external_id, "e2e-user", "admin subscriber send external id");
        assert(typeof adminSent.batch_id === "string" && adminSent.batch_id.length > 0, `admin subscriber send batch id empty: ${adminSendText}`);
        const adminReplay = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/notifications/send`, { method: "POST", headers: adminSendHeaders, body: adminSendBody });
        assertEqual(adminReplay.status, 202, "admin subscriber send replay status");
        assertEqual(await adminReplay.text(), adminSendText, "admin subscriber send replay body");
        let adminDetail = null;
        const adminDeadline = Date.now() + 30000;
        while (Date.now() < adminDeadline) {
          const notifyResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/notifications/${adminSent.id}`, { headers: { Cookie: adminCookie } });
          adminDetail = await notifyResponse.json();
          if (adminDetail.status === "completed") {
            break;
          }
          await sleep(250);
        }
        assert(adminDetail !== null, "admin notification detail was never fetched");
        assertEqual(adminDetail.status, "completed", "admin notification detail status");
        assertEqual(adminDetail.delivery_summary.delivered, 1, "admin notification delivered count");
        const activityResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/notifications?batch_id=${encodeURIComponent(adminSent.batch_id)}`, { headers: { Cookie: adminCookie } });
        assertEqual(activityResponse.status, 200, "admin activity list status");
        const activityText = await activityResponse.text();
        const activity = JSON.parse(activityText);
        assert(activity.data.length === 1, `admin activity batch rows: expected 1, got ${activity.data.length}`);
        assertEqual(activity.data[0].id, adminSent.id, "admin activity batch notification id");
        assertEqual(activity.data[0].admin_key_name, "e2e-admin", "admin activity actor");
        assert(!activityText.includes("e2e@example.com"), `admin activity leaks subscriber email: ${activityText}`);
        const emptyTopicResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/topics/announcements/send`, { method: "POST", headers: { ...adminSendHeaders, "Idempotency-Key": "e2e-empty-topic-1" }, body: JSON.stringify({ channels: ["in_app"], content: { body: "Empty topic" } }) });
        assertEqual(emptyTopicResponse.status, 202, "admin empty topic send status");
        const emptyTopicJson = await emptyTopicResponse.json();
        assertEqual(emptyTopicJson.subscriber_count, 0, "admin empty topic subscriber count");
        const emptyBatchResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/notifications/batches/${encodeURIComponent(emptyTopicJson.batch_id)}`, { headers: { Cookie: adminCookie } });
        assertEqual(emptyBatchResponse.status, 404, "admin empty topic batch status");
        const broadcastResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/broadcasts`, { method: "POST", headers: { ...adminSendHeaders, "Idempotency-Key": "e2e-broadcast-1" }, body: JSON.stringify({ audience: { type: "all" }, channels: ["in_app"], content: { title: "Everyone", body: "E2E broadcast" } }) });
        assertEqual(broadcastResponse.status, 202, "admin broadcast create status");
        const broadcastJson = await broadcastResponse.json();
        assert(broadcastJson.subscriber_count >= 1, `admin broadcast subscriber count: ${JSON.stringify(broadcastJson)}`);
        let broadcastDetail = null;
        const broadcastDeadline = Date.now() + 30000;
        while (Date.now() < broadcastDeadline) {
          const broadcastDetailResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/broadcasts/${broadcastJson.id}`, { headers: { Cookie: adminCookie } });
          broadcastDetail = await broadcastDetailResponse.json();
          if (broadcastDetail.status === "completed") {
            break;
          }
          await sleep(250);
        }
        assert(broadcastDetail !== null, "admin broadcast detail was never fetched");
        assertEqual(broadcastDetail.status, "completed", "admin broadcast status");
        assertEqual(broadcastDetail.admin_key_name, "e2e-admin", "admin broadcast actor");
        const healthResponse = await fetch(`${baseUrl}/api/v1/admin/instance/health`, { headers: { Authorization: `Bearer ${adminKey}` } });
        assertEqual(healthResponse.status, 200, "admin instance health status");
        const healthJson = await healthResponse.json();
        assertEqual(healthJson.status.database.reachable, true, "admin instance health database reachable");
        assertEqual(healthJson.doctor.ok, true, "admin instance health doctor ok");
      });
      await step("ui-flow", async () => {
        const upstream = await startExpoUpstream();
        let browser = null;
        try {
          const providerResponse = await fetch(`${baseUrl}/api/v1/admin/projects/e2e/providers`, {
            method: "POST",
            headers: { "Content-Type": "application/json", Cookie: adminCookie, "X-CSRF-Token": adminCsrf },
            body: JSON.stringify({
              type: "expo",
              name: "ui-push",
              priority: 1,
              config: { endpoint: upstream.url, use_fcm_v1: false },
              secret_env_refs: { access_token: "NOTI_E2E_EXPO_TOKEN" },
            }),
          });
          assertEqual(providerResponse.status, 201, "ui expo provider create status");
          browser = await launchBrowser();
          const context = await browser.newContext();
          const page = await context.newPage();
          page.setDefaultTimeout(15000);
          await page.goto(`${baseUrl}/admin`);
          await page.getByLabel("Your sign-in key").fill(adminKey);
          await page.getByRole("button", { name: "Sign in" }).click();
          await page.getByRole("link", { name: /E2E/ }).click();
          await page.getByLabel("Subscriber external ID").fill("e2e-user");
          await page.getByRole("button", { name: "Channels" }).click();
          await waitUntil(() => page.getByRole("checkbox", { name: /^Push/ }).isEnabled(), 15000, "push channel never became enabled");
          await page.getByRole("button", { name: "Message", exact: true }).click();
          await page.getByLabel("Headline (optional)").fill("UI E2E title");
          await page.getByLabel("Message", { exact: true }).fill("UI E2E body");
          await waitEnabled(page, "Review and send");
          await page.getByRole("button", { name: "Review and send" }).click();
          await waitEnabled(page, "Send now");
          await page.getByRole("button", { name: "Send now" }).click();
          await page.getByText("Message sent to e2e-user").waitFor();
          await page.getByText("Finished").first().waitFor();
          await page.getByRole("link", { name: "See this send in Activity" }).click();
          await page.getByRole("heading", { name: "Activity" }).waitFor();
          await page.getByRole("button", { name: /e2e-user/ }).first().click();
          await page.locator("span", { hasText: /^Push$/ }).waitFor();
          await page.getByText("Sent", { exact: true }).first().waitFor();
          await waitUntil(() => upstream.requests.length > 0, 15000, "fake expo upstream received no push");
          const sentRequest = upstream.requests[0];
          const sentBody = JSON.parse(sentRequest.body);
          assertEqual(sentBody.to, "ExponentPushToken[e2e-token]", "ui push target");
          assertEqual(sentBody.title, "UI E2E title", "ui push title");
          assertEqual(sentBody.body, "UI E2E body", "ui push body");
          assertEqual(sentRequest.headers.authorization, "Bearer e2e-expo-token", "ui push authorization");
        } finally {
          if (browser !== null) {
            await browser.close();
          }
          await upstream.close();
        }
      }, false, "built UI send through fake expo provider and Activity delivery");
    } catch (error) {
      if (!error || !error.e2eFatal) {
        failures.push("fatal");
        console.log(`[e2e] FAIL fatal: ${describe(error)}`);
      }
    }
    await teardown();
  } catch (error) {
    failures.push("teardown");
    console.log(`[e2e] FAIL teardown: ${describe(error)}`);
  }
  if (failures.length === 0) {
    console.log("[e2e] ALL PASS");
    process.exit(0);
  }
  console.log(`[e2e] FAILURES: ${failures.join(", ")}`);
  process.exit(1);
}

await main();
