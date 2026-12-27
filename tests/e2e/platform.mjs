import { createRequire } from "node:module";
import { randomUUID } from "node:crypto";
import assert from "node:assert/strict";
const { chromium } = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
)("playwright");
const browser = await chromium.launch({
  channel: process.env.BROWSER || "msedge",
  headless: true,
});
try {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).last().click();
  const url = process.env.URL || "http://127.0.0.1:8095";
  const channel = "site-" + Date.now();
  await page.goto(url + "/?ref=" + channel);
  await page.getByRole("link", { name: "体验收租", exact: true }).click();
  await click("生成示例账单");
  await page.getByText("应收 ¥1,956", { exact: true }).waitFor();
  await click("模拟全额收款");
  await page.getByText(/已结清 · 实收/).waitFor();
  await page.getByRole("link", { name: /创建自己的空白账本/ }).click();
  assert.equal(new URL(page.url()).searchParams.get("ref"), channel);
  const user = "演示" + Date.now(),
    password = randomUUID();
  await page.getByLabel("组织名称").fill("悦居公寓");
  await page.getByLabel("账号").fill(user);
  await page.getByLabel("密码").fill(password);
  await click("创建组织");
  await page.getByText("我的房源", { exact: true }).waitFor();
  assert.equal(await page.locator(".room").count(), 0);
  await page.getByText("第一步 · 添加房源").waitFor();
  assert(
    await page.evaluate(() => document.documentElement.scrollWidth <= 390),
  );
  await page.setViewportSize({ width: 1366, height: 920 });
  await click("添加房源");
  await page.getByLabel("楼栋名称").fill("花园楼");
  await page.getByLabel("月租").fill("1280");
  await click("预览并核对");
  await click("确认保存");
  await page.locator(".room").first().waitFor();
  assert.equal(await page.locator(".room").count(), 12);
  await click("设置");
  await page.getByText("当前组织").waitFor();
  await page.getByTitle("退出登录").click();
  await page.getByLabel("账号").fill(user);
  await page.getByLabel("密码").fill(password);
  await click("登录");
  await page.locator(".room").first().waitFor();
  assert.equal(await page.locator(".room").count(), 12);
  await page.locator(".room").first().click();
  await click("登记入住");
  await page.getByPlaceholder("姓名").fill("测试住户");
  await click("预览并核对");
  await click("确认保存");
  await page.locator(".veil").last().waitFor({ state: "hidden" });
  await page.locator(".room").first().click();
  await page.locator(".panel .row").first().click();
  await click("邀请租客");
  const invite = page.getByText("打开租客邀请");
  const href = await invite.getAttribute("href");
  await page.locator(".panel canvas").waitFor();
  const tenant = await browser.newPage({
    viewport: { width: 390, height: 844 },
  });
  tenant.setDefaultTimeout(8000);
  tenant.on("pageerror", (e) => errors.push(e.message));
  await tenant.goto(href);
  const residentLogin = { Name: "住户" + Date.now(), Password: randomUUID() };
  await tenant.getByLabel("租客账号").fill(residentLogin.Name);
  await tenant.getByLabel("密码").fill(residentLogin.Password);
  await tenant.getByRole("button", { name: "绑定租约" }).click();
  await tenant.getByText("费用账单").waitFor();
  assert(
    await tenant.evaluate(() => document.documentElement.scrollWidth <= 390),
  );
  await tenant.getByLabel("说明").fill("水龙头漏水");
  await tenant.getByText("发送申请").click();
  await tenant.getByText("待处理").waitFor();
  await page.reload();
  await click("查看申请");
  page.once("dialog", (dialog) => dialog.accept("明天上门"));
  await click("受理");
  await page.getByText("已受理").waitFor();
  await tenant.getByText("刷新").click();
  await tenant.getByText(/明天上门/).waitFor();
  const post = async (screen, path, data, org = "") => {
    const response = await screen.request.post(url + "/api/v2/" + path, {
      headers: { "X-Rent": "1", "X-Organization": org },
      data,
    });
    assert.equal(response.status(), 200, path);
    return response.json();
  };
  const state = await post(page, "state", {});
  const owner = (path, data) => post(page, path, data, state.OrganizationID);
  const original = state.Leases[0];
  const secondRoom = state.Rooms.find((r) => r.ID !== original.Room);
  const added = await owner("save", {
    Op: "入住",
    Key: randomUUID(),
    Revision: state.Revision,
    Lease: {
      Room: secondRoom.ID,
      Start: original.Start,
      End: original.End,
      Rent: 110000,
      Cycle: 1,
      Deposit: 12345,
    },
    People: [{ Name: "同一住户的第二份租约" }],
    Method: "现金",
  });
  const second = added.Leases.find((l) => l.Room === secondRoom.ID);
  const binding = (l) => ({ Lease: l.ID, Tenant: l.People[0] });
  const invitation = await owner("resident-invite", binding(second));
  await post(tenant, "resident/login", {
    ...residentLogin,
    Code: invitation.Invite,
  });
  const refresh = () =>
    tenant.getByRole("button", { name: "刷新", exact: true }).click();
  await refresh();
  await tenant
    .locator('select[aria-label="选择租约"] option')
    .nth(1)
    .waitFor({ state: "attached" });
  await owner("unlink", binding(original));
  await refresh();
  await tenant.getByText(/合同押金.*123\.45/).waitFor();
  assert.equal(await tenant.getByText(/明天上门/).count(), 0);
  assert.equal(
    await tenant.locator('select[aria-label="选择租约"] option').count(),
    1,
  );
  await owner("unlink", binding(second));
  await refresh();
  await tenant.getByText(/暂无授权租约/).waitFor();
  assert.equal(await tenant.getByText("费用账单").count(), 0);
  await tenant.context().clearCookies();
  await tenant.getByRole("button", { name: "刷新租约" }).click();
  await tenant.getByLabel("租客账号").waitFor();
  assert.equal(await tenant.getByText("我的租约").count(), 0);
  console.log(
    "Resident lease removal, fallback, unbound view and session expiry passed.",
  );
  if (url === "http://127.0.0.1:8095" || process.env.RENT_ACCEPT_PROJECT) {
    const { platformURL } = await import("../target.mjs");
    assert.equal(url, platformURL);
    const { readFileSync } = await import("node:fs");
    const keys = JSON.parse(readFileSync(".local/operators.json", "utf8"));
    const res = await fetch(url + "/api/v2/admin/login", {
      method: "POST",
      redirect: "error",
      headers: { "X-Rent": "1" },
      body: JSON.stringify({ Name: "ops", Password: keys.Admin }),
    });
    const dashboard = await res.json();
    assert(
      dashboard.Channels.some(
        (c) => c.Channel === channel && c.Registrations === 1 && c.Billed === 1,
      ),
    );
    await fetch(url + "/api/v2/admin/logout", {
      method: "POST",
      headers: {
        "X-Rent": "1",
        cookie: res.headers.get("set-cookie").split(";")[0],
      },
      body: "{}",
    });
  }
  await page.goto(url + "/help");
  await page.getByText("如何生成第一张账单？").waitFor();
  console.log(
    "public trial, empty signup, channel attribution and first bill passed",
  );
  assert.deepEqual(errors, []);
  console.log(
    "tenant invite, mobile binding, repair submission and reply passed",
  );
  console.log(
    "mobile registration, desktop room creation and persistent login passed",
  );
} finally {
  await browser.close();
}
