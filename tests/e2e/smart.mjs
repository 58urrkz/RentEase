import { createRequire } from "node:module";
import { checkExchange } from "../integration/contract.mjs";
import { randomUUID } from "node:crypto";
import assert from "node:assert/strict";
const base = process.env.URL || "http://127.0.0.1:8095";
const { chromium } = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
)("playwright");
const browser = await chromium.launch({
  channel: process.env.BROWSER || "msedge",
  headless: true,
});
function client(ctx) {
  let org = "";
  return async (path, data = {}, status = 200, token = "") => {
    const headers = { "X-Rent": "1" };
    if (token) headers.Authorization = "Bearer " + token;
    else headers["X-Organization"] = org;
    const res = await ctx.request.post(base + "/api/v2/" + path, {
      headers,
      data,
    });
    const x = await res.json();
    checkExchange(
      path,
      data,
      { ok: res.ok(), headers: new Headers(res.headers()) },
      x,
    );
    assert.equal(res.status(), status, path + " " + (x.message || ""));
    if (x.OrganizationID) org = x.OrganizationID;
    return x;
  };
}
try {
  const page = await browser.newPage({
    viewport: { width: 1366, height: 920 },
  });
  const other = await browser.newPage();
  const a = client(page.context()),
    b = client(other.context());
  const credentials = () => ({
    Name: randomUUID(),
    Password: randomUUID(),
    Organization: "测试组织",
  });
  await a("register", credentials());
  await b("register", credentials());
  const Room = {
    Building: "智能演示楼",
    Floor: "1",
    No: "101",
    Water: "3",
    Power: "1",
    Rent: 100000,
  };
  const save = (Op, Revision, x) =>
    a("save", { Op, Revision, Key: randomUUID(), ...x });
  const d = await save("房源", 0, { Room });
  const today = new Date(Date.now() - new Date().getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 10);
  const start = today.slice(0, 7) + "-01";
  const initial = await save("入住", 1, {
    Lease: {
      Room: d.Rooms[0].ID,
      Rent: 100000,
      Cycle: 1,
      Start: start,
      End: "2099-01-01",
    },
    People: [{ Name: "演示租客" }],
  });
  const lease = initial.Leases[0].ID;
  const bind = { Op: "绑定", Kind: "电表", Lease: lease };
  await b("device", bind, 422);
  const bound = await a("device", bind);
  const device = bound.Devices[0];
  const key = bound.DeviceSecret;
  assert(key && !(await a("state")).DeviceSecret);
  await b("device", { Op: "解除", ID: device.ID }, 422);
  const now = Math.floor(Date.now() / 1000) - 4;
  const report = (Reading, Observed, status = 200, token = key) =>
    b("device/report", { Reading, Observed }, status, token);
  await report(16000, now, 401, "wrong");
  await report(16000, now);
  await report(16000, now);
  await report(15000, now + 1, 422);
  await report(20000, now - 1, 422);
  await report(20000, now - 90000, 422);
  assert.equal((await a("state")).Devices[0].Reading, 16000);
  assert.equal((await a("state")).Revision, 2);
  assert(!((await b("state")).Devices || []).length);
  const external = [],
    errors = [];
  page.on("request", (r) => {
    if (r.url().startsWith("http") && !r.url().startsWith(base + "/"))
      external.push(r.url());
  });
  page.on("pageerror", (e) => errors.push(e.message));
  page.setDefaultTimeout(10000);
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).last().click();
  await page.goto(base + "/landlord");
  const open = async () => {
    await page.locator(".room").first().click();
    await page.locator(".panel .row").first().click();
    await click("抄表");
    await page
      .locator("summary")
      .filter({ hasText: "拍照识别与设备读数" })
      .click();
  };
  await open();
  await click("核对后采用电表读数");
  assert.equal(await page.getByLabel("电 · 累计读数").inputValue(), "16");
  const img = await page.evaluate(() => {
    const c = document.createElement("canvas");
    c.width = 640;
    c.height = 185;
    const ctx = c.getContext("2d");
    ctx.fillStyle = "#fff";
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.fillStyle = "#111";
    ctx.font = "bold 128px Arial";
    ctx.fillText("12345", 90, 135);
    return c.toDataURL().split(",")[1];
  });
  await page.getByLabel("上传表照").setInputFiles({
    name: "digits.png",
    mimeType: "image/png",
    buffer: Buffer.from(img, "base64"),
  });
  await page
    .getByText("识别读数 12345", { exact: true })
    .waitFor({ timeout: 30000 });
  assert.equal(await page.getByLabel("水 · 累计读数").inputValue(), "0");
  await click("核对后填入水表");
  assert.equal(await page.getByLabel("水 · 累计读数").inputValue(), "12345");
  await page.getByLabel("水 · 累计读数").fill("12");
  await click("预览并核对");
  await page.getByText("确认保存", { exact: true }).waitFor();
  assert.equal((await a("state")).Revision, 2);
  await click("确认保存");
  await page.locator(".veil").last().waitFor({ state: "hidden" });
  const saved = await a("state");
  assert.equal(saved.Revision, 3);
  assert.equal(
    saved.Bills.at(-1).Lines.reduce((s, x) => s + x.Amount, 0),
    5200,
  );
  assert.deepEqual(external, []);
  await a("device", { Op: "解除", ID: device.ID });
  await report(20000, now + 2, 401);
  await page.reload();
  await open();
  await page.getByLabel("电 · 累计读数").fill("17");
  assert.equal(await page.getByLabel("电 · 累计读数").inputValue(), "17");
  await save("收款", 3, {
    ID: saved.Bills.at(-1).ID,
    Amount: 5200,
    Date: today,
    Method: "现金",
  });
  await page.reload();
  await click("统计");
  await page.getByText("经营分析助手").waitFor();
  await page
    .locator(".insights p")
    .filter({ hasText: "净收款 ¥52，较上月增加¥52" })
    .waitFor();
  await click("优先催收");
  await other.goto(base + "/landlord");
  await other.getByRole("button", { name: "统计", exact: true }).last().click();
  await other.getByText("经营分析助手").waitFor();
  await other
    .locator(".insights p")
    .filter({ hasText: "净收款 ¥0，较上月持平" })
    .waitFor();
  assert(!(await other.locator("body").innerText()).includes("智能演示楼"));
  assert.deepEqual(errors, []);
  console.log(
    "local OCR, confirmation, manual fallback, device isolation, replay and metrics passed",
  );
} finally {
  await browser.close();
}
