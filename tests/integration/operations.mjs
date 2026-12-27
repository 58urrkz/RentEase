import { readFileSync } from "node:fs";
import { checkExchange } from "./contract.mjs";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { createRequire } from "node:module";
import { platformURL as url } from "../target.mjs";
const secret = JSON.parse(readFileSync(".local/operators.json", "utf8"));
const { chromium } = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
)("playwright");
function client() {
  let cookie = "",
    org = "";
  return async (path, body = {}, status = 200) => {
    const response = await fetch(url + "/api/v2/" + path, {
      method: "POST",
      redirect: "error",
      headers: { "X-Rent": "1", "X-Organization": org, cookie },
      body: JSON.stringify(body),
    });
    assert.equal(response.status, status, path + " unexpected status");
    if (response.headers.has("set-cookie"))
      cookie = response.headers.get("set-cookie").split(";")[0];
    const result = await response.json();
    checkExchange(path, body, response, result);
    if (result.OrganizationID) org = result.OrganizationID;
    return result;
  };
}
const admin = client(),
  support = client(),
  owner = client(),
  guest = client();
const id = randomUUID().slice(0, 12);
const creds = { Name: "运营测试" + id, Password: randomUUID() };
const initial = await owner("register", {
  ...creds,
  Organization: "测试组织" + id,
});
await owner("admin/state", {}, 401);
await admin("admin/login", { Name: "ops", Password: "invalid" }, 401);
let op = await admin("admin/login", { Name: "ops", Password: secret.Admin });
// A scheduled run may overlap login. Wait for its final, coherent snapshot.
for (let i = 0; i < 30 && !op.Health.LatestBilling.FinishedAt; i++) {
  await new Promise((resolve) => setTimeout(resolve, 500));
  op = await admin("admin/state");
}
assert(op.Health.Open > 0 && op.Counts.组织 > 0);
assert(op.Health.Billing > 0);
const scan = op.Health.LatestBilling;
assert(scan.StartedAt > 0 && scan.FinishedAt >= scan.StartedAt);
assert.equal(scan.FinishedAt, op.Health.Billing);
assert.equal(scan.ScanFailed, false);
assert.equal(scan.Failed, 0);
assert(scan.Scanned >= 0 && scan.Issued >= 0);
assert(Array.isArray(op.Latency) && op.Pool.Waits >= 0);
assert(op.Events.some((x) => x.Operation === "登录失败"));
assert(op.LoginAlerts.some((x) => x.Portal === "运营" && x.Status === 401));
assert(
  op.LoginAlerts.every(
    (x) => Object.keys(x).sort().join(",") === "At,Portal,RequestID,Status",
  ),
);
for (const key of [
  "Bills",
  "Entries",
  "Tenants",
  "Leases",
  "Files",
  "Members",
  "Settings",
])
  assert(!(key in op));
await admin("state", {}, 401);
const basic = await support("admin/login", {
  Name: "support",
  Password: secret.Support,
});
assert(!basic.Users && !basic.Organizations && !basic.Events && !basic.Health);
assert(!basic.LoginAlerts);
assert(!basic.Latency && !basic.Pool);
assert(!basic.Growth && !basic.Channels);
await support("admin/publish", { Title: "不应发布", Body: id }, 403);
await support(
  "admin/organization",
  { ID: initial.OrganizationID, Enabled: false },
  403,
);
const a = await admin("admin/state", { Search: id });
const user = a.Users.find((x) => x.Name === creds.Name);
assert(user && a.Organizations.some((x) => x.ID === initial.OrganizationID));
for (const [kind, ID] of [
  ["user", user.ID],
  ["organization", initial.OrganizationID],
]) {
  await admin("admin/" + kind, { ID }, 422);
  await admin("admin/" + kind, { ID, Enabled: null }, 422);
}
assert.equal((await owner("state")).OrganizationID, initial.OrganizationID);
const Recovery = (await owner("recovery-code", { Current: creds.Password }))
  .Recovery;
const reset = { Name: creds.Name, Recovery, Password: randomUUID() };
await admin("admin/user", { ID: user.ID, Enabled: false });
await owner("recover", reset, 422);
await admin("admin/user", { ID: user.ID, Enabled: true });
await owner("recover", reset, 422);
await owner("login", creds);
const report = await owner("feedback", { Body: id, Category: "故障反馈" });
const t = report.Tickets[0];
const invite = await owner("invite", { Name: "工单隔离" + id, Role: "只读" });
const g = await guest("login", {
  Name: "工单隔离" + id,
  Password: randomUUID(),
  Code: invite.Invite,
});
assert(!g.Tickets?.length);
const reply = {
  ID: t.ID,
  Status: "已解决",
  Reply: "已核对",
  Revision: t.Revision,
};
await support("admin/reply", reply);
await admin("admin/reply", reply, 422);
assert.equal((await owner("state")).Tickets[0].Reply, reply.Reply);
const post = await admin("admin/publish", {
  Title: "公告" + id,
  Body: "演示回归",
});
const notice = post.Notices.find((x) => x.Title === "公告" + id);
assert((await owner("state")).Notices.some((x) => x.ID === notice.ID));
const visitor = client();
const room = await owner("save", {
  Op: "房源",
  Revision: 0,
  Key: randomUUID(),
  Room: {
    Building: "演示",
    No: "101",
    Floor: "1",
    Rent: 100000,
    Water: "3",
    Power: "1",
  },
});
const ledger = await owner("save", {
  Op: "入住",
  Revision: 1,
  Key: randomUUID(),
  Lease: {
    Room: room.Rooms[0].ID,
    Start: "2026-01-01",
    End: "2026-02-01",
    Cycle: 1,
    Rent: 100000,
  },
  People: [{ Name: "测试住户" }],
});
const token = (
  await owner("resident-invite", {
    Lease: ledger.Leases[0].ID,
    Tenant: ledger.Tenants[0].ID,
  })
).Invite;
const residentCreds = { Name: randomUUID(), Password: randomUUID() };
const resident = await visitor("resident/login", {
  ...residentCreds,
  Code: token,
});
assert(!resident.Notices?.some((x) => x.ID === notice.ID));
await visitor("resident/notice-read", { ID: notice.ID }, 422);
const msg = {
  Title: "租客通知" + id,
  Body: "测试内容",
  Audience: "租客",
  Key: randomUUID(),
};
await support("admin/template", msg, 403);
await admin("admin/publish", { ...msg, Audience: "未知" }, 422);
const template = (await admin("admin/template", msg)).Templates.find(
  (t) => t.Title === msg.Title,
);
const [published, replayed] = await Promise.all([
  admin("admin/publish", msg),
  admin("admin/publish", msg),
]);
assert.equal(replayed.NoticeTotal, post.NoticeTotal + 1);
assert.equal(published.NoticeTotal, replayed.NoticeTotal);
await admin("admin/state", { NoticePage: -1 }, 422);
const tenantNotice = published.Notices.find((x) => x.Title === msg.Title);
assert.equal(
  (await admin("admin/publish", msg)).Notices.filter(
    (x) => x.Title === msg.Title,
  ).length,
  1,
);
await admin("admin/publish", { ...msg, Body: "changed" }, 422);
await admin("admin/remove-template", { ID: template.ID });
assert(!(await owner("state")).Notices.some((x) => x.ID === tenantNotice.ID));
await owner("notice-read", { ID: tenantNotice.ID }, 422);
const beforeRead = (await visitor("resident/state")).Notices.find(
  (x) => x.ID === tenantNotice.ID,
);
assert(!beforeRead.Read && !beforeRead.Author && !beforeRead.Readers);
await Promise.all(
  [1, 2].map(() => visitor("resident/notice-read", { ID: tenantNotice.ID })),
);
assert.equal(
  (await admin("admin/state")).Notices.find((x) => x.ID === tenantNotice.ID)
    .Readers,
  1,
);
await admin("admin/withdraw", { ID: tenantNotice.ID });
await visitor("resident/notice-read", { ID: tenantNotice.ID }, 422);
assert(
  !(await visitor("resident/state")).Notices?.some(
    (x) => x.ID === tenantNotice.ID,
  ),
);
await owner("notice-read", { ID: notice.ID });
assert.equal(
  (await guest("state")).Notices.find((x) => x.ID === notice.ID).Read,
  false,
);
await admin("admin/withdraw", { ID: notice.ID });
assert(!(await owner("state")).Notices?.some((x) => x.ID === notice.ID));
for (const [type, ID] of [
  ["user", user.ID],
  ["organization", initial.OrganizationID],
]) {
  await admin("admin/" + type, { ID, Enabled: false });
  await owner("state", {}, 401);
  await owner("login", creds, 422);
  if (type === "user") await guest("state");
  else await guest("state", {}, 401);
  await admin("admin/" + type, { ID, Enabled: true });
  await owner("state", {}, 401);
  await owner("login", creds);
}
await admin("admin/logout");
await admin("admin/state", {}, 401);
const browser = await chromium.launch({
  channel: process.env.BROWSER || "msedge",
  headless: true,
});
try {
  const page = await browser.newPage({
    viewport: { width: 1366, height: 920 },
  });
  page.setDefaultTimeout(7000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(url + "/admin");
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
  await page.getByLabel("运营账号").fill("ops");
  await page.getByLabel("密码").fill(secret.Admin);
  await click("登录");
  await page.getByText("已出账组织", { exact: true }).waitFor();
  await page.getByText("七日留存率", { exact: true }).waitFor();
  await page.getByText("模拟净收款", { exact: true }).waitFor();
  await click("公告");
  const title = "双端消息" + id;
  await page.getByLabel("接收范围").selectOption("全部");
  await page.getByLabel("公告标题").fill(title);
  await page.getByLabel("公告正文").fill("请查看通知");
  page.once("dialog", (dialog) => dialog.accept());
  await click("发布公告");
  const item = page.locator("article").filter({ hasText: title }).last();
  await item.getByText(title, { exact: true }).waitFor();
  const mobile = await browser.newPage({
    viewport: { width: 390, height: 844 },
  });
  mobile.setDefaultTimeout(8000);
  const login = await mobile.request.post(url + "/api/v2/resident/login", {
    headers: { "X-Rent": "1" },
    data: residentCreds,
  });
  assert.equal(login.status(), 200);
  await mobile.goto(url + "/tenant");
  await mobile
    .getByText(/站内通知/)
    .first()
    .click();
  await mobile.locator("summary").filter({ hasText: title }).click();
  await mobile.getByRole("button", { name: "确认已读", exact: true }).click();
  await mobile
    .getByText("全部已读", { exact: true })
    .or(
      mobile
        .locator("summary")
        .filter({ hasText: title })
        .getByText("已读", { exact: true }),
    )
    .first()
    .waitFor();
  await item.getByRole("button", { name: "撤回" }).click();
  await item.getByText(/1 个账号确认已读/).waitFor();
  await mobile.reload();
  await mobile.getByText("我的租约", { exact: true }).waitFor();
  assert.equal(await mobile.getByText(title).count(), 0);
  await mobile.close();
  console.log(
    "notice templates, audience boundaries, mobile receipts, duplicate requests and recall passed",
  );
  await click("成员账号");
  await page.getByPlaceholder("输入名称或完整编号").fill(id);
  await click("查询");
  await page.getByText(creds.Name, { exact: true }).waitFor();
  await click("反馈工单");
  await page.getByText(id, { exact: true }).waitFor();
  await click("系统监控");
  await page.getByText("自动出账", { exact: true }).waitFor();
  if (await page.getByText(/正在扫描|等待首次扫描/).count()) {
    await page.waitForTimeout(1000);
    await click("刷新");
  }
  await page.getByText("本轮全部成功", { exact: true }).waitFor();
  await page.getByText(/最近一次全部成功/).waitFor();
  // Simulate the two alert states in the browser without corrupting demo data.
  for (const interrupted of [false, true]) {
    await page.route(
      "**/api/v2/admin/state",
      async (route) => {
        const json = structuredClone(op);
        Object.assign(json.Health.LatestBilling, {
          Scanned: 7, Failed: 2, Issued: 3, ScanFailed: interrupted,
        });
        await route.fulfill({ json });
      },
      { times: 1 },
    );
    await click("刷新");
    await page.getByRole("alert")
      .filter({ hasText: interrupted ? "扫描中断" : "部分组织出账失败" })
      .waitFor();
    await page.getByText(/已检查 7 个组织.*失败 2 个.*新增 3 张账单/).waitFor();
    assert.equal(await page.getByText("本轮全部成功", { exact: true }).count(), 0);
  }
  await click("刷新");
  await page.getByText("本轮全部成功", { exact: true }).waitFor();
  await page.getByText("服务端错误", { exact: true }).waitFor();
  await page.getByText("接口响应时间", { exact: true }).waitFor();
  await page.getByText(/运营工作台 · P95/).waitFor();
  await page.getByText("登录异常记录", { exact: true }).waitFor();
  await click("操作审计");
  await page
    .getByText(/停用组织/)
    .first()
    .waitFor();
  await click("退出 ops");
  await page.getByLabel("运营账号").waitFor();
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
console.log(
  "operations browser, access boundaries, suspension, feedback, audit and announcements passed",
);
