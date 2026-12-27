import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { setTimeout as delay } from "node:timers/promises";
import { inspectServices, observe } from "../../scripts/monitor.mjs";
const [project, address] = process.argv.slice(2);
assert.match(project, /^rentease-load-[0-9a-f]{32}$/);
assert.match(address, /^127\.0\.0\.1:\d+$/);
const docker = (...args) =>
  execFileSync("docker", args, {
    encoding: "utf8",
    timeout: 45000,
    windowsHide: true,
  }).trim();
const service = (name) =>
  docker(
    "ps",
    "--filter",
    "label=com.docker.compose.project=" + project,
    "--filter",
    "label=com.docker.compose.service=" + name,
    "--format",
    "{{.ID}}",
  );
const app = service("app"),
  db = service("db");
assert.match(app, /^[0-9a-f]{12}$/);
assert.match(db, /^[0-9a-f]{12}$/);
assert.equal(docker("port", app, "8090/tcp"), address);
const state = { services: {}, queue: [] };
async function sample(healthy) {
  const result = inspectServices(project, ["app", "db"]);
  assert.equal(result.docker, true);
  observe(state, result, project);
  return result.app === healthy && result.db === healthy;
}
async function check(healthy) {
  for (let i = 0; i < 50; i++) {
    if (await sample(healthy)) {
      await delay(500);
      if (await sample(healthy)) return;
    }
    await delay(1000);
  }
  assert.fail("Health transition timed out");
}
async function probe(path, expected) {
  const res = await fetch("http://" + address + path, {
    signal: AbortSignal.timeout(5000),
    redirect: "error",
  });
  assert.equal(res.status, expected);
}
await check(true);
await probe("/readyz", 204);
try {
  docker("stop", "--time", "20", db);
  await probe("/healthz", 204);
  await probe("/readyz", 503);
  await check(false);
  assert.deepEqual(state.queue.map((e) => e.service + ":" + e.status).sort(), [
    "app:firing",
    "db:firing",
  ]);
} finally {
  docker("start", db);
}
await check(true);
await probe("/readyz", 204);
assert.deepEqual(
  state.queue
    .slice(2)
    .map((e) => e.service + ":" + e.status)
    .sort(),
  ["app:resolved", "db:resolved"],
);
assert.equal(service("app"), app);
console.log(
  "Temporary MySQL outage: live 204, ready 503 then 204; both alerts fired and resolved once.",
);
