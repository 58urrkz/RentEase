import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
const [, , address, c, r] = process.argv;
const mixedSeconds = Number(process.argv[5] ?? 0);
assert(
  Number.isInteger(mixedSeconds) && mixedSeconds >= 0 && mixedSeconds <= 300,
);
assert.match(address, /^127\.0\.0\.1:\d+$/);
const workers = Number(c),
  rounds = Number(r);
assert(
  Number.isInteger(workers) &&
    workers >= 1 &&
    workers <= 32 &&
    Number.isInteger(rounds) &&
    rounds >= 1 &&
    rounds <= 100,
);
const base = "http://" + address;
for (let i = 0; i < 40; i++) {
  if (
    await fetch(base + "/readyz", { signal: AbortSignal.timeout(3000) })
      .then((x) => x.status === 204)
      .catch(() => false)
  )
    break;
  await delay(500);
}
const samples = new Map();
let phase = "";
async function call(ctx, path, data, measure = false) {
  const t = performance.now();
  const res = await fetch(base + "/api/v2/" + path, {
    method: data ? "POST" : "GET",
    headers: {
      "X-Rent": "1",
      cookie: ctx.cookie || "",
      "X-Organization": ctx.id || "",
    },
    body: JSON.stringify(data),
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  assert.equal(
    res.status,
    200,
    path + " " + res.status + " request " + res.headers.get("x-request-id"),
  );
  const x = await res.json();
  if (measure) {
    if (!samples.has(phase + path)) samples.set(phase + path, []);
    samples.get(phase + path).push(performance.now() - t);
  }
  if (path === "register") {
    ctx.cookie = res.headers.get("set-cookie").split(";")[0];
    ctx.id = x.OrganizationID;
  }
  return x;
}
function room(ctx, i) {
  return {
    Key: randomUUID(),
    Op: "房源",
    Revision: i,
    Room: {
      Building: ctx.tag,
      Floor: "1",
      No: String(101 + i),
      Water: "3",
      Power: "1",
      Rent: 90000,
    },
  };
}
const orgs = await Promise.all(
  Array.from({ length: 4 }, async () => {
    const ctx = { tag: randomUUID().slice(0, 8) };
    await call(ctx, "register", {
      Name: randomUUID(),
      Password: randomUUID(),
      Organization: ctx.tag,
    });
    let d;
    for (let i = 0; i < 10; i++) d = await call(ctx, "save", room(ctx, i));
    const day = new Date(Date.now() + 28800000).toISOString().slice(0, 10);
    d = await call(ctx, "save", {
      Key: randomUUID(),
      Op: "入住",
      Revision: 10,
      Lease: {
        Room: d.Rooms[0].ID,
        Start: day,
        End: "2099-01-01",
        Rent: 90000,
        Cycle: 1,
      },
      People: [{ Name: "模拟住户" }],
    });
    ctx.payment = {
      Key: randomUUID(),
      Op: "收款",
      Revision: 11,
      ID: d.Bills[0].ID,
      Date: day,
      Amount: 100,
      Method: "现金",
    };
    return ctx;
  }),
);
const start = performance.now();
await Promise.all(
  Array.from({ length: workers }, async (_, w) => {
    for (let i = 0; i < rounds; i++) {
      const ctx = orgs[(i + w) % 4];
      const path = (i + w * 2) % 2 ? "state" : "rooms?page=1&size=5";
      const data = await call(
        ctx,
        path,
        path === "state" ? {} : undefined,
        true,
      );
      const rows = path === "state" ? data.Rooms : data.Items;
      assert.equal(rows.length, path === "state" ? 10 : 5);
      assert(rows.every((room) => room.Building === ctx.tag));
      if (path === "state") assert.equal(data.OrganizationID, ctx.id);
    }
  }),
);
const seconds = (performance.now() - start) / 1000;
console.log(
  "read workers=" +
    workers +
    " requests=" +
    workers * rounds +
    " requests/s=" +
    ((workers * rounds) / seconds).toFixed(1),
);
await Promise.all(
  orgs.flatMap((ctx) =>
    Array.from({ length: 4 }, () => call(ctx, "save", ctx.payment, true)),
  ),
);
for (const ctx of orgs) {
  const d = await call(ctx, "state", {});
  assert.equal(d.Revision, 12);
  assert.equal(
    d.Entries.filter((e) => e.Kind === "收款" && e.Amount === 100).length,
    1,
  );
}
if (mixedSeconds) {
  phase = "mixed/";
  const stop = performance.now() + mixedSeconds * 1000;
  await Promise.all([
    ...orgs.map(async (ctx) => {
      ctx.writes = 0;
      while (performance.now() < stop) {
        const action = {
          ...ctx.payment,
          Key: randomUUID(),
          Revision: 12 + ctx.writes,
          Amount: 1,
        };
        const d = await call(ctx, "save", action, true);
        ctx.writes++;
        assert.equal(d.Revision, 12 + ctx.writes);
        await delay(500);
      }
    }),
    ...Array.from({ length: workers }, async (_, w) => {
      let i = w;
      while (performance.now() < stop) {
        const ctx = orgs[i++ % 4];
        if ((i + w) % 2 === 0) {
          const d = await call(ctx, "state", {}, true);
          assert.equal(d.OrganizationID, ctx.id);
          assert(d.Rooms.every((x) => x.Building === ctx.tag));
          assert.equal(
            d.Entries.filter((x) => x.Kind === "收款").length,
            d.Revision - 11,
          );
        } else {
          const d = await call(ctx, "rooms?page=1&size=5", undefined, true);
          assert.equal(d.Items.length, 5);
          assert(d.Items.every((x) => x.Building === ctx.tag));
        }
        await delay(50);
      }
    }),
  ]);
  for (const ctx of orgs) {
    const d = await call(ctx, "state", {});
    assert.equal(d.Revision, 12 + ctx.writes);
    assert.equal(
      d.Entries.filter((e) => e.Kind === "收款").reduce(
        (n, e) => n + e.Amount,
        0,
      ),
      100 + ctx.writes,
    );
  }
  console.log(
    "Mixed ledger snapshots and receipts reconciled over " +
      mixedSeconds +
      "s.",
  );
}
for (const [path, values] of samples) {
  values.sort((a, b) => a - b);
  const pct = (n) => values[Math.ceil(n * values.length) - 1].toFixed(1);
  console.log(
    path +
      " n=" +
      values.length +
      " p50=" +
      pct(0.5) +
      "ms p95=" +
      pct(0.95) +
      "ms max=" +
      pct(1) +
      "ms",
  );
}
console.log(
  "Four organizations isolated, 16 duplicate submissions produced exactly four receipts.",
);
