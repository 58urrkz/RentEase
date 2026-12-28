import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import { lstat, realpath, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { prepare, verify, check } from "../../scripts/preflight.mjs";

const dir = mkdtempSync(join(tmpdir(), "rent-preflight-试用-"));
try {
  prepare(dir);
  assert.throws(() => prepare(dir), /拒绝覆盖/);
  const { config, credentials } = check(dir);
  for (const mutate of [
    ({ app }) => { app.environment.RENT_SIMULATE_PAYMENTS = "1"; },
    ({ app }) => { app.environment.RENT_TOTP_SUPPORT = app.environment.RENT_TOTP_OPS; },
    ({ db }) => { db.ports = [{ target: 3306 }]; },
    ({ web }) => { web.ports[0].host_ip = "0.0.0.0"; },
    ({ backup }) => { backup.volumes.find((v) => v.target === "/backup").source = dir; },
    ({ backup }) => { backup.healthcheck.disable = true; },
  ]) {
    const invalid = structuredClone(config);
    mutate(invalid.services);
    assert.throws(() => verify(invalid, credentials, join(dir, ".local/staging-backups")));
  }
  process.env.DB_PASSWORD = "x".repeat(64);
  assert.throws(() => check(dir), /外部环境覆盖/);
  console.log("Preflight rejected overwrites, external exposure, credential reuse, simulation and backup mistakes.");
} finally {
  assert.equal(await realpath(dir), join(await realpath(tmpdir()), basename(dir)));
  await rm(dir, { recursive: true, maxRetries: 3, retryDelay: 200 });
  await assert.rejects(lstat(dir), { code: "ENOENT" });
}
