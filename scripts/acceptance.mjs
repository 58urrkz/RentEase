import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { randomBytes, randomUUID } from "node:crypto";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { lstat, realpath, rm } from "node:fs/promises";
import { basename, join } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const run = "accept-" + randomBytes(12).toString("hex");
const env = { ...process.env, RENT_CONTRACT_RUN: run };
delete env.RENT_ACCEPT_PROJECT;
delete env.FIRST;
delete env.URL;
delete env.COMPOSE_PROFILES;
const local = join(root, ".local");
mkdirSync(local, { recursive: true });
const scratch = mkdtempSync(join(local, run + "-"));
const work = join(scratch, ".local");
mkdirSync(work);
const empty = join(scratch, "empty.env");
writeFileSync(empty, "");

function execute(cmd, args, options = {}) {
  return execFileSync(cmd, args, {
    cwd: root, env, timeout: 480000, windowsHide: true, encoding: "utf8",
    stdio: ["pipe", "inherit", "inherit"], ...options,
  });
}
function test(name, settings = env) {
  console.log("Running", name);
  execute(process.execPath, [join(root, "tests", name + ".mjs")],
    { cwd: scratch, env: settings });
}

async function stack(mode, fn) {
  const project = "rentease-" + run + "-" + mode;
  const platform = mode === "platform";
  const config = {
    ...env, ACCEPT_PLATFORM: platform ? "1" : "0",
    DB_PASSWORD: randomUUID(), SETUP_CODE: randomUUID(),
  };
  const compose = (args, options) => execute("docker", [
    "compose", "-p", project, "--env-file", empty, "-f", "deploy/compose.yaml",
    "-f", "deploy/compose.acceptance.yaml", ...args,
  ], { env: config, ...options });
  try {
    compose(["up", "-d", "--build", "--wait", "--wait-timeout", "180", "app"]);
    const addr = compose(["port", "app", "8090"], { stdio: "pipe" }).trim();
    assert.match(addr, /^127\.0\.0\.1:\d{4,5}$/);
    const settings = { ...env, URL: "http://" + addr };
    if (platform) {
      settings.RENT_ACCEPT_PROJECT = project;
      const keys = JSON.stringify({ Admin: randomUUID(), Support: randomUUID() });
      compose(["exec", "-T", "app", "/rent", "init-operators"], { input: keys });
      writeFileSync(join(work, "operators.json"), keys, { mode: 0o600 });
    } else {
      settings.FIRST = config.SETUP_CODE;
    }
    await fn((name) => test(name, settings));
  } finally {
    compose(["down", "--volumes", "--rmi", "local"]);
  }
}

try {
  // The HTTPS rehearsal builds the same binary and archive used by both stacks.
  execute(process.execPath, ["scripts/tls-test.mjs"]);
  await stack("platform", async (platform) => {
    platform("integration/platform");
    const retryAt = Date.now() + 61000;
    await stack("family", (family) => {
      family("e2e/smoke");
      family("integration/integration");
    });
    await delay(Math.max(0, retryAt - Date.now()));
    for (const name of [
      "e2e/platform", "integration/operations", "e2e/assets", "e2e/pilot",
      "integration/commerce", "e2e/listings", "e2e/smart", "e2e/recovery",
    ]) platform(name);
  });
  execute(process.execPath, ["tests/integration/contract.mjs", "--coverage"]);
  console.log("Isolated acceptance passed.", run);
} finally {
  // On Node 24.4 for Windows, rmSync can silently leave files under a CJK path.
  assert.equal(await realpath(scratch), join(await realpath(local), basename(scratch)));
  await rm(scratch, { recursive: true, maxRetries: 3, retryDelay: 200 });
  await assert.rejects(lstat(scratch), { code: "ENOENT" });
}
