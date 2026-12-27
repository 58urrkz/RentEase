import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync, writeFileSync, renameSync, mkdirSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { setTimeout as sleep } from "node:timers/promises";

export function inspectServices(
  project,
  services = ["app", "db", "web", "backup"],
) {
  if (!/^[a-z0-9][a-z0-9_-]{0,80}$/.test(project))
    throw Error("Invalid project");
  let rows;
  try {
    const docker = (args) =>
      execFileSync("docker", args, {
        encoding: "utf8",
        timeout: 10000,
        windowsHide: true,
        stdio: ["ignore", "pipe", "pipe"],
      }).trim();
    // Older Docker CLIs lack the ps HealthStatus template field. Ask inspect
    // for just the service label and state, never the container environment.
    const ids = docker([
      "ps", "--all", "--quiet", "--no-trunc",
      "--filter", "label=com.docker.compose.project=" + project,
      "--filter", "label=com.docker.compose.oneoff=False",
    ]).split(/\r?\n/).filter(Boolean);
    rows = ids.length
      ? docker([
          "inspect", "--type", "container", "--format",
          '{{index .Config.Labels "com.docker.compose.service"}}|{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}',
          ...ids,
        ]).split(/\r?\n/).map((line) => line.split("|"))
      : [];
  } catch {
    return { docker: false };
  }
  const checks = { docker: true };
  for (const service of services) {
    const matching = rows.filter(([name]) => name === service);
    checks[service] =
      matching.length > 0 &&
      matching.every(
        ([, state, health]) =>
          state === "running" &&
          (health === "healthy" || (service === "web" && health === "none")),
      );
  }
  return checks;
}
export function observe(state, checks, project, now = new Date()) {
  for (const [service, ok] of Object.entries(checks)) {
    const s = (state.services[service] ??= { failures: 0, down: false });
    s.failures = ok ? 0 : Math.min(2, s.failures + 1);
    if ((!ok && s.failures === 2 && !s.down) || (ok && s.down)) {
      s.down = !ok;
      state.queue.push({
        id: randomUUID(),
        project,
        service,
        status: ok ? "resolved" : "firing",
        at: now.toISOString(),
      });
    }
  }
}
export async function deliver(state, send, save) {
  while (state.queue.length) {
    await send(state.queue[0]);
    state.queue.shift();
    save();
  }
}
export async function notify(event, url, post = fetch) {
  if (!url) return;
  const response = await post(url, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Idempotency-Key": event.id,
    },
    body: JSON.stringify(event),
    redirect: "error",
    signal: AbortSignal.timeout(5000),
  });
  await response.body?.cancel();
  if (!response.ok) throw Error("Delivery failed");
}
async function main() {
  const project = process.argv[2] || "rentease-staging";
  const endpoint = process.env.RENT_ALERT_WEBHOOK;
  delete process.env.RENT_ALERT_WEBHOOK;
  const once = process.argv[3] === "--once";
  if (endpoint && new URL(endpoint).protocol !== "https:")
    throw Error("HTTPS required");
  if (!/^[a-z0-9][a-z0-9_-]{0,80}$/.test(project))
    throw Error("Invalid project");
  const dir = new URL("../.local/", import.meta.url);
  mkdirSync(dir, { recursive: true });
  const file = new URL("monitor-" + project + ".json", dir);
  const tmp = new URL("monitor-" + project + ".tmp", dir);
  let state = { services: {}, queue: [] };
  try {
    state = JSON.parse(readFileSync(file, "utf8"));
  } catch (e) {
    if (e.code !== "ENOENT") throw e;
  }
  const save = () => {
    writeFileSync(tmp, JSON.stringify(state), { mode: 0o600 });
    renameSync(tmp, file);
  };
  console.log(
    "Monitor started",
    project,
    endpoint ? "webhook enabled" : "log only",
  );
  for (;;) {
    const checks = inspectServices(project);
    const pending = state.queue.length;
    if (pending && state.webhook && !endpoint)
      throw Error("Pending notifications require a webhook");
    if (pending && !state.webhook) {
      for (const event of state.queue) console.log(JSON.stringify(event));
      state.queue = [];
    }
    state.webhook = Boolean(endpoint);
    const old = state.queue.length;
    observe(state, checks, project);
    save();
    for (const event of state.queue.slice(old))
      console.log(JSON.stringify(event));
    try {
      await deliver(state, (event) => notify(event, endpoint), save);
    } catch {
      console.error("Webhook delivery pending, retrying next interval");
    }
    if (once) {
      console.log(JSON.stringify(checks));
      if (state.queue.length || Object.values(checks).includes(false))
        process.exitCode = 2;
      return;
    }
    await sleep(30000);
  }
}
if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  main().catch(() => {
    console.error(
      "Monitor stopped. Check configuration, pending events and state storage.",
    );
    process.exitCode = 1;
  });
}
