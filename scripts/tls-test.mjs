import { execFileSync } from "node:child_process";
import { randomBytes, randomUUID, createHmac } from "node:crypto";
import { request } from "node:https";
import { fileURLToPath } from "node:url";
import { mkdirSync } from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";
import { inspectServices, observe } from "./monitor.mjs";
import { checkExchange } from "../tests/integration/contract.mjs";

const cwd = fileURLToPath(new URL("../", import.meta.url));
const project = "rentease-tls-" + randomBytes(12).toString("hex");
const seed = randomBytes(20);
function base32(key) {
  const bits = Array.from(key, (b) => b.toString(2).padStart(8, "0")).join("");
  return bits
    .match(/.{5}/g)
    .map((s) => "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"[parseInt(s, 2)])
    .join("");
}
function otp() {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const digest = createHmac("sha1", seed).update(counter).digest();
  return String(
    (digest.readUInt32BE(digest.at(-1) & 15) & 0x7fffffff) % 1000000,
  ).padStart(6, "0");
}
function run(binary, args, options = {}) {
  const { env = process.env, input } = options;
  return execFileSync(binary, args, {
    cwd,
    env,
    input,
    encoding: "utf8",
    timeout: 240000,
    windowsHide: true,
    stdio: ["pipe", "pipe", "inherit"],
  }).trim();
}
if (!process.argv.includes("--built")) {
  mkdirSync(new URL("../bin/", import.meta.url), { recursive: true });
  if (process.platform === "win32")
    run("powershell.exe", [
      "-NoProfile",
      "-Command",
      "npm.cmd --prefix frontend run build; exit $LASTEXITCODE",
    ]);
  else run("npm", ["--prefix", "frontend", "run", "build"]);
  run(
    "go",
    [
      "-C",
      "backend",
      "build",
      "-trimpath",
      "-o",
      "../bin/rent-linux",
      "./cmd/server",
    ],
    {
      env: { ...process.env, GOOS: "linux", GOARCH: "amd64", CGO_ENABLED: "0" },
    },
  );
}
const images = run("docker", [
  "image",
  "ls",
  "--format",
  "{{.Repository}}:{{.Tag}}",
]).split(/\r?\n/);
const env = {
  ...process.env,
  DB_PASSWORD: randomUUID(),
  SETUP_CODE: randomUUID(),
  RENT_TOTP_OPS: base32(seed),
  RENT_TOTP_SUPPORT: base32(randomBytes(20)),
  PLATFORM_BACKUP_PATH: "rehearsal",
  DOMAIN: "localhost",
  BIND: "127.0.0.1",
  HTTPS_PORT: "443",
  CADDY_IMAGE: images.includes("mirror.gcr.io/library/caddy:2-alpine")
    ? "mirror.gcr.io/library/caddy:2-alpine"
    : "caddy:2-alpine",
};
const compose = (args, input) =>
  run(
    "docker",
    [
      "compose",
      "-p",
      project,
      "-f",
      "deploy/compose.yaml",
      "-f",
      "deploy/compose.staging.yaml",
      "-f",
      "deploy/compose.tls-test.yaml",
      ...args,
    ],
    { env, input },
  );
const exec = (service, ...args) => compose(["exec", "-T", service, ...args]);
const config = JSON.parse(compose(["config", "--format", "json"]));
assert.equal(config.services.web.ports.length, 1);
assert.equal(config.services.web.ports[0].host_ip, "127.0.0.1");
assert(!config.services.app.ports?.length && !config.services.db.ports?.length);
assert.equal(
  config.services.backup.volumes.find((v) => v.target === "/backup").type,
  "volume",
);
for (const volume of Object.values(config.volumes))
  assert(volume.name.startsWith(project + "_") && !volume.external);
try {
  compose(["up", "-d", "--wait", "--wait-timeout", "160", "--build"]);
  assert(Object.values(inspectServices(project)).every(Boolean));
  const address = compose(["port", "web", "443"]);
  assert.match(address, /^127\.0\.0\.1:\d+$/);
  const port = Number(address.split(":")[1]);
  let ca;
  for (let i = 0; i < 20; i++) {
    ca = exec(
      "web",
      "sh",
      "-c",
      "cat /data/caddy/pki/authorities/local/root.crt 2>/dev/null || true",
    );
    if (ca) break;
    await delay(500);
  }
  assert(ca.includes("BEGIN CERTIFICATE"));
  const origin = "https://localhost:" + port;
  async function call(path, data, headers = {}, expected = 200) {
    const response = await new Promise((resolve, reject) => {
      const req = request(
        origin + path,
        {
          family: 4,
          ca,
          agent: false,
          method: data ? "POST" : "GET",
          signal: AbortSignal.timeout(10000),
          headers: {
            "X-Rent": "1",
            Origin: origin,
            "Content-Type": "application/json",
            ...headers,
          },
        },
        resolve,
      );
      req.on("error", reject);
      req.end(JSON.stringify(data));
    });
    assert.equal(
      response.statusCode,
      expected,
      path + " " + response.statusCode,
    );
    assert.equal(response.headers["x-frame-options"], "DENY");
    assert.equal(response.headers["x-content-type-options"], "nosniff");
    let body = "";
    for await (const chunk of response) body += chunk;
    // Cross-origin protection runs before the JSON API middleware.
    if (path.startsWith("/api/v2/") && !headers.Origin) {
      checkExchange(
        path.slice("/api/v2/".length),
        data,
        {
          ok: response.statusCode === 200,
          headers: new Headers(response.headers),
        },
        JSON.parse(body),
      );
    }
    const cookie = response.headers["set-cookie"]?.[0];
    if (cookie)
      assert(
        /; HttpOnly/i.test(cookie) &&
          /; Secure/i.test(cookie) &&
          /; SameSite=Strict/i.test(cookie),
      );
    return {
      cookie: cookie?.split(";")[0],
      x: data && body && expected === 200 ? JSON.parse(body) : body,
    };
  }
  for (const path of ["/", "/admin", "/tenant", "/landlord", "/help"])
    assert((await call(path)).x.includes('id="app"'));
  await call("/readyz", null, {}, 204);
  const trial = await call("/api/v2/trial", {
    Rent: 85000,
    Water: 0,
    Power: 0,
    Paid: true,
  });
  assert.equal(trial.x.Due, 0);
  assert.equal(trial.x.Received, 85000);
  const user = {
    Name: randomUUID(),
    Password: randomUUID(),
    Organization: "TLS演示",
  };
  const { cookie, x } = await call("/api/v2/register", user);
  assert(cookie && x.OrganizationID);
  const session = { Cookie: cookie, "X-Organization": x.OrganizationID };
  assert.equal(
    (await call("/api/v2/state", {}, session)).x.Subscription.Simulation,
    false,
  );
  await call(
    "/api/v2/state",
    {},
    { ...session, Origin: "https://unrelated.invalid" },
    403,
  );
  const admin = { Name: "ops", Password: randomUUID() };
  const plan = x.Subscription.Plans.find((p) => p.Tier === 1);
  await call(
    "/api/v2/subscription",
    { Op: "下单", Tier: 1, Key: randomUUID(), Revision: plan.Revision },
    session,
    422,
  );
  assert.equal(
    (await call("/api/v2/state", {}, session)).x.Subscription.Orders?.length ||
      0,
    0,
  );
  const save = async (payload) =>
    (await call("/api/v2/save", { Key: randomUUID(), ...payload }, session)).x;
  const rooms = await save({
    Op: "房源",
    Revision: 0,
    Room: {
      Building: "演示楼",
      Floor: "1",
      No: "101",
      Water: "3",
      Power: "1",
      Rent: 90000,
    },
  });
  const day = new Date(Date.now() + 28800000).toISOString().slice(0, 10);
  const ledger = await save({
    Op: "入住",
    Revision: 1,
    Lease: {
      Room: rooms.Rooms[0].ID,
      Start: day,
      End: "2099-01-01",
      Cycle: 1,
      Rent: 90000,
    },
    People: [{ Name: "测试住户" }],
  });
  const link = await call(
    "/api/v2/resident-invite",
    { Lease: ledger.Leases[0].ID, Tenant: ledger.Tenants[0].ID },
    session,
  );
  const tenant = await call("/api/v2/resident/login", {
    Name: randomUUID(),
    Password: randomUUID(),
    Code: link.x.Invite,
  });
  assert(tenant.cookie && tenant.x.Bills.length > 0);
  const tenantSession = { Cookie: tenant.cookie };
  await call("/api/v2/resident/logout", {}, tenantSession);
  await call("/api/v2/resident/state", {}, tenantSession, 401);
  compose(
    ["exec", "-T", "app", "/rent", "init-operators"],
    JSON.stringify({ Admin: admin.Password, Support: randomUUID() }),
  );
  await call("/api/v2/admin/login", admin, {}, 401);
  const challenge = { ...admin, Code: otp() };
  const op = await call("/api/v2/admin/login", challenge);
  assert(op.cookie && op.x.Role === "管理员");
  const adminSession = { Cookie: op.cookie };
  // Global settings are changed only in this disposable schema.
  const Plan = { ...plan, Rooms: plan.Rooms + 1 };
  const changed = await call("/api/v2/admin/plan", { Plan }, adminSession);
  const updated = changed.x.Commerce.Plans.find((p) => p.Tier === plan.Tier);
  assert.equal(updated.Revision, plan.Revision + 1);
  assert.equal(updated.Rooms, Plan.Rooms);
  await call("/api/v2/admin/plan", { Plan }, adminSession, 422);
  const Campaign = { Code: "TLS_TEST", Discount: 100, Capacity: 1, Days: 2 };
  await call("/api/v2/admin/promotion", { Campaign }, adminSession);
  const disabled = await call(
    "/api/v2/admin/disable-promotion",
    { ID: Campaign.Code },
    adminSession,
  );
  assert.equal(
    disabled.x.Commerce.Campaigns.find((c) => c.Code === Campaign.Code).Enabled,
    false,
  );
  assert.equal(op.x.Growth.Previous, 0);
  assert.equal(op.x.Growth.Active, 1);
  assert.equal(op.x.Growth.Billed, 1);
  const alt = {
    Name: randomUUID(),
    Password: randomUUID(),
    Organization: "留存对照",
    Channel: "campaign",
  };
  const second = await call("/api/v2/register", alt);
  for (const oid of [x.OrganizationID, second.x.OrganizationID])
    assert.match(oid, /^[a-f0-9]{32}$/);
  const sql =
    "UPDATE organization_events SET created=NOW()-INTERVAL 9 DAY WHERE organization_id='" +
    second.x.OrganizationID +
    "';" +
    "INSERT INTO organization_events(organization_id,operation,request_id,created) VALUES " +
    "('" +
    x.OrganizationID +
    "','登录',UUID(),NOW()-INTERVAL 8 DAY)," +
    "('" +
    x.OrganizationID +
    "','登录',UUID(),NOW()-INTERVAL 10 DAY)," +
    "('" +
    second.x.OrganizationID +
    "','自动出账',UUID(),NOW());";
  compose(
    [
      "exec",
      "-T",
      "db",
      "sh",
      "-c",
      "MYSQL_PWD=$MYSQL_PASSWORD mysql --default-character-set=utf8mb4 -urent rent",
    ],
    sql,
  );
  const metrics = (await call("/api/v2/admin/state", {}, adminSession)).x
    .Growth;
  assert.equal(metrics.Organizations, 2);
  assert.equal(metrics.Previous, 2);
  assert.equal(metrics.Retained, 1);
  assert.equal(metrics.Active, 1);
  assert.equal(metrics.Paid, 0);
  assert.equal(metrics.Payments30, 0);
  const invite = await call(
    "/api/v2/invite",
    { Name: alt.Name, Role: "经办" },
    session,
  );
  await call("/api/v2/login", {
    Name: alt.Name,
    Password: alt.Password,
    Code: invite.x.Invite,
  });
  const before = (await call("/api/v2/admin/state", {}, adminSession)).x
    .Channels;
  assert.equal(before.find((c) => c.Channel === "campaign").Billed, 0);
  await call(
    "/api/v2/admin/template",
    { Title: "备份测试", Body: "仅用于本机恢复演练", Audience: "房东" },
    adminSession,
  );
  for (let i = 0; i < 51; i++) {
    await call(
      "/api/v2/admin/publish",
      {
        Title: "分页测试" + i,
        Body: "演练",
        Audience: "房东",
        Key: randomUUID(),
      },
      adminSession,
    );
  }
  const first = (
    await call("/api/v2/admin/state", { NoticePage: 1 }, adminSession)
  ).x;
  const older = (
    await call("/api/v2/admin/state", { NoticePage: 2 }, adminSession)
  ).x;
  assert.equal(first.Notices.length, 50);
  assert.equal(older.Notices.length, 1);
  assert.equal(
    new Set([...first.Notices, ...older.Notices].map((n) => n.ID)).size,
    51,
  );
  assert.equal((await call("/api/v2/state", {}, session)).x.Notices.length, 50);
  const archived = (
    await call(
      "/api/v2/admin/withdraw",
      { NoticePage: 2, ID: older.Notices[0].ID },
      adminSession,
    )
  ).x;
  assert.equal(archived.Notices[0].Published, false);
  console.log(
    "51 publications paged, recipient window limited and older notice withdrawn.",
  );
  await call("/api/v2/admin/login", challenge, {}, 401);
  await call("/api/v2/notice-read", { ID: first.Notices[0].ID }, session);
  await call("/api/v2/logout", {}, session);
  await call("/api/v2/state", {}, session, 401);
  const again = await call("/api/v2/login", {
    Name: user.Name,
    Password: user.Password,
  });
  await call(
    "/api/v2/transfer",
    { Name: alt.Name, Current: user.Password, Confirm: "转交管理员" },
    { ...session, Cookie: again.cookie },
  );
  const after = (await call("/api/v2/admin/state", {}, adminSession)).x
    .Channels;
  assert.deepEqual(after, before);
  console.log(
    "Activity windows, distinct return visits, billing exclusion and channel stability passed.",
  );
  // Only this disposable project gets deliberately inconsistent ledgers.
  // These are fixture inserts, not requests to a payment service.
  const fixtureID = (i) => i.toString(16).padStart(32, "0");
  const fixtures = [];
  for (let i = 1; i <= 225; i++) {
    const status = i <= 2 ? "已支付" : i <= 4 ? "已退款" : "已取消";
    fixtures.push(
      "INSERT INTO service_orders(id,organization_id,request_key,tier,price,amount,status,created) VALUES " +
      "('" + fixtureID(i) + "','" + x.OrganizationID + "','" + fixtureID(i) +
      "',1,100,100,'" + status + "','2025-02-01 00:00:00');",
    );
  }
  function movement(i, order, kind, amount, time) {
    fixtures.push(
      "INSERT INTO service_transactions(id,order_id,kind,amount,created) VALUES " +
      "('" + fixtureID(i) + "','" + fixtureID(order) + "','" + kind + "'," +
      amount + ",'" + time + "');",
    );
  }
  movement(1, 1, "模拟支付", 99, "2025-02-01 16:00:00");
  movement(2, 2, "模拟支付", 101, "2025-02-02 15:59:59");
  // Order 3 has neither payment nor refund. Order 4 is correct across two days.
  movement(3, 4, "模拟支付", 100, "2025-02-01 15:59:59");
  movement(4, 4, "模拟退款", -100, "2025-02-02 16:00:00");
  compose(
    ["exec", "-T", "db", "sh", "-c",
      "MYSQL_PWD=$MYSQL_PASSWORD mysql --default-character-set=utf8mb4 -urent rent"],
    fixtures.join("\n"),
  );
  const state = (await call("/api/v2/admin/state", {}, adminSession)).x;
  assert.equal(state.Commerce.Difference, 0);
  assert(!state.Commerce.Orders.some((o) => o.ID === fixtureID(1)));
  const reconcile = async (q) => (await call("/api/v2/admin/reconcile", q, adminSession)).x;
  const flagged = await reconcile({ IssuesOnly: true });
  assert.equal(flagged.Checked, 225);
  assert.equal(flagged.Problems, 3);
  assert.equal(flagged.Total, 3);
  assert.deepEqual(flagged.Items.map((r) => r.Difference), [0, 1, -1]);
  assert.deepEqual(flagged.Items.map((r) => r.Issue), ["缺少支付流水", "支付金额不符", "支付金额不符"]);
  const detail = await reconcile({ ID: fixtureID(4) });
  assert.equal(detail.Problems, 0);
  assert.equal(detail.Items[0].Paid, 100);
  assert.equal(detail.Items[0].Refunded, 100);
  const seen = new Set();
  for (let page = 1; page <= 12; page++) {
    const result = await reconcile({ Page: page });
    assert.equal(result.Page, page);
    assert.equal(result.Total, 225);
    for (const line of result.Items) seen.add(line.ID);
  }
  assert.equal(seen.size, 225);
  const statement = async (Day) => (await call("/api/v2/admin/statement", { Day }, adminSession)).x;
  assert.deepEqual((await statement("2025-02-02")).Items.map((v) => v.Amount), [99, 101]);
  assert.deepEqual((await statement("2025-02-01")).Items.map((v) => v.Kind), ["支付"]);
  assert.deepEqual((await statement("2025-02-03")).Items, [{ Order: fixtureID(4), Kind: "退款", Amount: -100 }]);
  console.log("225 orders, offsetting mismatches, missing refund pair, pagination and Beijing day boundaries passed.");
  const dump = compose(["run", "--rm", "--no-deps", "backup", "once"]);
  assert.match(dump, /^created \/backup\/platform-\d{8}-\d{6}-\d{9}\.sql$/);
  const file = dump.split(" ").at(-1);
  assert.equal(
    exec(
      "backup",
      "sh",
      "-c",
      'test -s "$1" || exit 1; for t in organizations notice_templates notice_publications notice_reads; do grep -q "INSERT INTO .$t." "$1" || exit 1; done; echo verified',
      "check",
      file,
    ),
    "verified",
  );
  const restored = run("pwsh", [
    "-NoProfile",
    "-File",
    "tests/integration/backup.ps1",
    "-Project",
    project,
    "-Name",
    file.slice("/backup/".length),
  ]);
  assert.match(
    restored,
    /isolated import, persistent data and session checks passed/,
  );
  console.log("Isolated platform restore matched persistent source data.");
  // Only this test project's throwaway rehearsal volume is writable here.
  // The older startup backup remains in place during the fault.
  const alerts = { services: {}, queue: [] };
  async function waitForBackup(healthy) {
    let consecutive = 0;
    for (let i = 0; i < 25; i++) {
      const checks = inspectServices(project, ["backup"]);
      assert.equal(checks.docker, true);
      observe(alerts, checks, project);
      consecutive = checks.backup === healthy ? consecutive + 1 : 0;
      if (consecutive === 2) return;
      await delay(1000);
    }
    assert.fail("Backup health transition timed out");
  }
  await waitForBackup(true);
  exec("backup", "bash", "-c", 'printf "damage" >> "$1"', "fixture", file);
  await waitForBackup(false);
  const replacement = compose(["run", "--rm", "--no-deps", "backup", "once"]);
  assert.notEqual(replacement, dump);
  await waitForBackup(true);
  assert.deepEqual(
    alerts.queue.map((e) => [e.service, e.status]),
    [
      ["backup", "firing"],
      ["backup", "resolved"],
    ],
  );
  console.log(
    "Latest backup damage detected and recovery confirmed by Docker and monitor.",
  );
  console.log(
    "Local staging passed: trusted localhost TLS, five pages, secure cookies, origin checks, TOTP replay, logout, simulated payments disabled, isolated SQL backup.",
  );
} finally {
  compose(["down", "--volumes", "--rmi", "local"]);
}
