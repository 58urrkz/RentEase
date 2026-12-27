import assert from "node:assert/strict";
import { checkExchange } from "./contract.mjs";
import { readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { createRequire } from "node:module";
import { platformURL as base, platformDB } from "../target.mjs";
const keys = JSON.parse(readFileSync(".local/operators.json", "utf8"));
const suffix = randomUUID().slice(0, 12);
const password = randomUUID();
function client() {
  let cookie = "",
    org = "";
  return async (path, params = {}, expected = 200) => {
    const res = await fetch(base + "/api/v2/" + path, {
      method: "POST",
      redirect: "error",
      headers: { cookie, "X-Rent": "1", "X-Organization": org },
      body: JSON.stringify(params),
    });
    const result = await res.json();
    checkExchange(path, params, res, result);
    assert(
      (Array.isArray(expected) ? expected : [expected]).includes(res.status),
      path + " " + res.status + " " + (result.message || ""),
    );
    if (res.headers.has("set-cookie"))
      cookie = res.headers.get("set-cookie").split(";")[0];
    if (result.OrganizationID) org = result.OrganizationID;
    return result;
  };
}
const ops = client(),
  support = client(),
  a = client(),
  b = client();
const operator = await ops("admin/login", {
  Name: "ops",
  Password: keys.Admin,
});
const initialDifference = operator.Commerce.Difference;
const baseline = operator.Growth;
assert.equal(initialDifference, 0);
const pricing = operator.Commerce.Plans;
const p = pricing.find((p) => p.Tier === 1);
await support("admin/login", { Name: "support", Password: keys.Support });
await support("admin/refund", { ID: "none" }, 403);
for (const path of ["admin/reconcile", "admin/statement"]) {
  await support(path, { Day: "2025-02-02" }, 403);
  await client()(path, { Day: "2025-02-02" }, 401);
}
await ops("admin/reconcile", { ID: "短编号" }, 422);
await ops("admin/reconcile", { Page: -1 }, 422);
await ops("admin/statement", { Day: "2025-02-29" }, 422);
await ops("admin/statement", {}, 422);
const creds = {
  Channel: "activity-" + suffix,
  Name: "套餐" + suffix,
  Password: password,
  Organization: "体验" + suffix,
};
const info = await a("register", creds);
await a("admin/statement", { Day: "2025-02-02" }, 401);
await a("admin/reconcile", {}, 401);
assert.equal(info.Subscription.Current.Tier, 0);
await b("register", { ...creds, Name: "对照" + suffix });
const trial = { Op: "试用", Key: randomUUID(), Tier: 1, Revision: p.Revision };
const first = await a("subscription", trial);
const afterTrial = await ops("admin/state");
assert.equal(afterTrial.Growth.Paid, baseline.Paid);
assert.equal(afterTrial.Growth.Payments30, baseline.Payments30);
assert.equal(first.Subscription.Current.Tier, 1);
assert.equal((await a("subscription", trial)).Subscription.Orders.length, 1);
await a("subscription", { ...trial, Key: randomUUID() }, 422);
const code = "SALE" + suffix.replace("-", "").toUpperCase();
await ops("admin/promotion", {
  Campaign: { Code: code, Discount: 100, Capacity: 1, Days: 2, Bonus: 5 },
});
const order = {
  Op: "下单",
  Tier: 1,
  Revision: p.Revision,
  Key: randomUUID(),
  Coupon: code,
  Amount: 1,
};
const draft = await a("subscription", order);
const row = draft.Subscription.Orders.find((o) => o.Status === "待支付");
assert.equal(row.Amount, p.Price - 100);
assert.equal((await a("subscription", order)).Subscription.Orders.length, 2);
await b("subscription", { Op: "支付", ID: row.ID }, 422);
const other = (await b("subscription", order)).Subscription.Orders[0];
const pay = (fn, ID, expected = 200) =>
  fn("subscription", { Op: "支付", ID }, expected);
const attempts = await Promise.all([
  pay(a, row.ID, [200, 422]),
  pay(b, other.ID, [200, 422]),
]);
assert.equal(attempts.filter((x) => x.Subscription).length, 1);
const [winner, ID] = attempts[0].Subscription ? [a, row.ID] : [b, other.ID];
await Promise.all([pay(winner, ID), pay(winner, ID)]);
let report = (await ops("admin/state")).Commerce;
assert.equal(report.Campaigns.find((x) => x.Code === code).Used, 1);
assert.equal(report.Payments.filter((x) => x.Order === ID).length, 1);
const successful = report.Orders.find((x) => x.ID === ID);
assert.equal(successful.Bonus, 5);
assert.equal(
  Date.parse(successful.Ends + "Z") - Date.parse(successful.Starts + "Z"),
  35 * 86400000,
);
const renew = (
  await winner("subscription", { ...order, Coupon: "", Key: randomUUID() })
).Subscription.Orders.find((o) => o.Status === "待支付");
const payments = await Promise.all([
  pay(winner, renew.ID),
  pay(winner, renew.ID),
]);
assert.equal(
  payments[1].Subscription.Orders.find((x) => x.ID === renew.ID).Starts,
  successful.Ends,
);
await ops("admin/refund", { ID }, 422);
const paid = await ops("admin/state");
assert.equal(paid.Growth.Paid, baseline.Paid + 1);
assert.equal(
  paid.Growth.Payments30,
  baseline.Payments30 + row.Amount + renew.Amount,
);
assert.equal(paid.Channels.find((x) => x.Channel === creds.Channel).Paid, 1);
await Promise.all([
  ops("admin/refund", { ID: renew.ID }),
  ops("admin/refund", { ID: renew.ID }),
]);
await ops("admin/refund", { ID });
await pay(winner, ID);
const refunded = await ops("admin/state");
report = refunded.Commerce;
assert.equal(refunded.Growth.Paid, baseline.Paid);
assert.equal(
  refunded.Growth.Refunds30,
  baseline.Refunds30 + row.Amount + renew.Amount,
);
assert.equal(
  refunded.Channels.find((x) => x.Channel === creds.Channel).Paid,
  0,
);
assert.equal(report.Difference, 0);
assert.equal(report.Payments.filter((x) => x.Order === ID).length, 2);
assert.equal(report.Orders.find((x) => x.ID === ID).Status, "已退款");
const detail = await ops("admin/reconcile", { ID });
assert.equal(detail.Checked, 1);
assert.equal(detail.Problems, 0);
assert.equal(detail.Items[0].Refunded, row.Amount);
assert.equal(detail.Items[0].Paid, row.Amount);
assert.equal(detail.Items[0].Difference, 0);
assert(detail.Items[0].PaymentID && detail.Items[0].RefundID);
assert.equal((await ops("admin/reconcile", { ID, IssuesOnly: true })).Total, 0);
const paidAt = report.Payments.find(
  (t) => t.ID === detail.Items[0].PaymentID,
).Created;
const Day = new Date(Date.parse(paidAt.replace(" ", "T") + "Z") + 28800000)
  .toISOString()
  .slice(0, 10);
const daily = await ops("admin/statement", { Day });
assert.deepEqual(
  daily.Items.find((v) => v.Order === ID && v.Kind === "支付"),
  { Order: ID, Kind: "支付", Amount: row.Amount },
);
const events = (await ops("admin/state")).Events;
assert(
  events.some((e) => e.Operation === "读取平台日流水" && e.Target === Day),
);
const room = {
  Building: "独立测试",
  No: "101",
  Floor: "1",
  Rent: 20000,
  Water: "3",
  Power: "1",
};
const save = (Op, Revision, extra, status) =>
  a("save", { Op, Revision, Key: randomUUID(), ...extra }, status);
const count = pricing[0].Rooms + 1;
assert(count <= p.Rooms && count <= 500);
const rooms = await save("批量", 0, {
  Rows: Array.from({ length: count }, (_, i) => ({
    Op: "房源",
    Room: { ...room, No: String(i + 1) },
  })),
});
await save("入住", 1, {
  Lease: {
    Room: rooms.Rooms[0].ID,
    Start: "2026-01-01",
    End: "2026-02-01",
    Rent: 20000,
    Cycle: 1,
  },
  People: [{ Name: "测试租客" }],
});
const trialID = first.Subscription.Orders[0].ID;
assert.match(trialID, /^[0-9a-f]{32}$/);
assert.match(info.OrganizationID, /^[0-9a-f]{32}$/);
const sql =
  "UPDATE service_orders SET starts=NOW()-INTERVAL 2 DAY,ends=NOW()-INTERVAL 1 DAY WHERE id='" +
  trialID +
  "' AND organization_id='" +
  info.OrganizationID +
  "' AND status='试用'; SELECT ROW_COUNT();";
const changed = execFileSync(
  "docker",
  [
    "exec",
    "-i",
    platformDB,
    "bash",
    "-c",
    "MYSQL_PWD=$MYSQL_PASSWORD mysql --default-character-set=utf8mb4 -N -urent rent",
  ],
  { input: sql },
);
assert.equal(
  changed.toString().trim(),
  "1",
  "only the new trial should be expired",
);
const expired = await a("state");
assert.equal(expired.Subscription.Current.Tier, 0);
assert.equal(expired.Rooms.length, count);
assert.equal(expired.Bills[0].Lines[0].Amount, 20000);
await save("房源", 2, { Room: { ...room, No: "new" } }, 422);
assert.equal((await a("state")).Rooms.length, count);
const { chromium } = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
)("playwright");
const browser = await chromium.launch({
  channel: process.env.BROWSER || "msedge",
  headless: true,
});
try {
  const page = await browser.newPage({
    viewport: { width: 1366, height: 920 },
  });
  page.setDefaultTimeout(8000);
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).last().click();
  await page.goto(base + "/landlord");
  await page.getByLabel("账号").fill(creds.Name);
  await page.getByLabel("密码").fill(password);
  await click("登录");
  await click("账单");
  const [download] = await Promise.all([
    page.waitForEvent("download", { timeout: 20000 }),
    click("Excel"),
  ]);
  assert(download.suggestedFilename().endsWith(".xlsx"));
  const Excel = createRequire(
    new URL("../../frontend/package.json", import.meta.url),
  )("exceljs");
  const workbook = await new Excel.Workbook().xlsx.readFile(
    await download.path(),
  );
  assert(workbook.worksheets[0].getSheetValues().some((r) => r?.[5] === 200));
  await click("设置");
  await page.getByText("会员与订单 · 免费版").click();
  await click("选择个人版");
  await page.getByText("取消订单", { exact: true }).first().waitFor();
  await page.goto(base + "/admin");
  await page.getByLabel("运营账号").fill("ops");
  await page.getByLabel("密码").fill(keys.Admin);
  await click("登录");
  await click("会员与交易");
  await click("优惠活动");
  await page.getByText(new RegExp(code)).first().waitFor();
  await click("逐单对账");
  await page.getByText(/已核对 .* 笔订单/).waitFor();
  await page.getByLabel("对账订单号").fill(ID);
  await click("核对订单");
  await page.getByText("一致 · 已退款").waitFor();
  await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/admin/reconcile") && r.ok()),
    click("刷新"),
  ]);
  await page.getByText("一致 · 已退款").waitFor();
  await page.getByText("核查流水").click();
  await page.getByText("退款流水 " + detail.Items[0].RefundID).waitFor();
  await click("账单比对");
  await page.getByLabel("对账日").fill(Day);
  const [statement] = await Promise.all([
    page.waitForEvent("download"),
    click("导出平台流水"),
  ]);
  const content = readFileSync(await statement.path(), "utf8");
  const prefix = ID + ",支付,";
  assert(content.includes(prefix + row.Amount));
  const uploads = [];
  page.on("request", (request) => {
    if (request.method() === "POST")
      uploads.push([
        new URL(request.url()).pathname,
        request.postData() === JSON.stringify({ Day }),
      ]);
  });
  const upload = (value) =>
    page.getByLabel("选择对账文件").setInputFiles({
      name: "statement.csv",
      mimeType: "text/csv",
      buffer: Buffer.from(value),
    });
  await upload(content);
  await page.getByText(/一致 .* 笔 · 差异 0 笔/).waitFor();
  await upload(content.replace(prefix + row.Amount, prefix + (row.Amount + 1)));
  await page.getByText("金额不符 · 支付").waitFor();
  const [diff] = await Promise.all([
    page.waitForEvent("download"),
    click("下载差异明细"),
  ]);
  assert(
    readFileSync(await diff.path(), "utf8").includes(
      prefix + row.Amount + "," + (row.Amount + 1) + ",金额不符",
    ),
  );
  await upload(content + Day + "," + prefix + row.Amount + "\r\n");
  await page.getByRole("alert").filter({ hasText: "重复" }).waitFor();
  assert.equal(await page.getByText("下载差异明细").count(), 0);
  assert.deepEqual(uploads, [
    ["/api/v2/admin/statement", true],
    ["/api/v2/admin/statement", true],
  ]);
  console.log(
    "Admin-only per-order and daily reconciliation, downloads, local-only comparison and duplicate rejection passed.",
  );
} finally {
  await browser.close();
}
console.log(
  "trial expiry, limits, original Excel data, promotion race, renewals, payment and refund replay, reconciliation and browser passed",
);
