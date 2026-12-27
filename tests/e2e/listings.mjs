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
const errors = [];
function client(ctx) {
  let org = "";
  return async (path, body = {}, status = 200) => {
    const res = await ctx.request.post(base + "/api/v2/" + path, {
      headers: { "X-Rent": "1", "X-Organization": org },
      data: body,
    });
    const data = await res.json();
    checkExchange(
      path,
      body,
      { ok: res.ok(), headers: new Headers(res.headers()) },
      data,
    );
    assert.equal(res.status(), status, path + " " + (data.message || ""));
    if (data.OrganizationID) org = data.OrganizationID;
    return data;
  };
}
try {
  const page = await browser.newPage({
    viewport: { width: 1366, height: 900 },
  });
  const visitor = await browser.newPage({
    viewport: { width: 375, height: 812 },
  });
  for (const p of [page, visitor]) {
    p.setDefaultTimeout(8000);
    p.on("pageerror", (e) => errors.push(e.message));
  }
  const a = client(page.context()),
    b = client(visitor.context());
  const credentials = () => ({
    Name: randomUUID(),
    Password: randomUUID(),
    Organization: "非公开组织",
  });
  await a("register", credentials());
  const Room = {
    Building: "内部楼栋",
    Floor: "2",
    No: "206",
    Rent: 234567,
    Water: "3",
    Power: "1",
  };
  const d = await a("save", {
    Op: "房源",
    Room,
    Revision: 0,
    Key: randomUUID(),
  });
  const id = d.Rooms[0].ID;
  await page.goto(base + "/landlord");
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).last().click();
  await page.locator(".room").first().click();
  await page.locator(".manage summary").click();
  await page.getByLabel("招租标题").fill("朝南一居室");
  await page.getByLabel("公开位置").fill("城南公园附近");
  await page.getByLabel("公开月租").fill("1500");
  await page.getByLabel("房源说明").fill("步行可达地铁站");
  page.once("dialog", (d) => d.accept());
  await click("发布招租");
  const link = await page
    .getByRole("link", { name: "查看公开页" })
    .getAttribute("href");
  const Token = link.split("#")[1];
  const [poster] = await Promise.all([
    page.waitForEvent("download", { timeout: 20000 }),
    click("下载海报"),
  ]);
  assert(poster.suggestedFilename().endsWith(".png"));
  await poster.saveAs(".local/listing.png");
  const fromFrontend = createRequire(
    new URL("../../frontend/package.json", import.meta.url),
  );
  const { readFileSync } = await import("node:fs");
  const png = readFileSync(".local/listing.png").toString("base64");
  const decoder = await browser.newPage();
  await decoder.addScriptTag({ path: fromFrontend.resolve("jsqr") });
  const decoded = await decoder.evaluate(async (data) => {
    const img = new Image();
    img.src = "data:image/png;base64," + data;
    await img.decode();
    const canvas = document.createElement("canvas");
    canvas.width = img.width;
    canvas.height = img.height;
    const ctx = canvas.getContext("2d");
    ctx.drawImage(img, 0, 0);
    return window.jsQR(
      ctx.getImageData(0, 0, img.width, img.height).data,
      img.width,
      img.height,
    )?.data;
  }, png);
  await decoder.close();
  assert.equal(decoded, link, "poster QR must resolve to this listing");
  const details = await b("listing-public/show", { Token });
  assert.deepEqual(details, {
    Title: "朝南一居室",
    District: "城南公园附近",
    Description: "步行可达地铁站",
    Rent: 150000,
  });
  await visitor.goto(link);
  await visitor.getByText("朝南一居室", { exact: true }).waitFor();
  assert(
    await visitor.evaluate(() => document.documentElement.scrollWidth <= 375),
  );
  await visitor.getByLabel("称呼", { exact: true }).fill("测试访客");
  await visitor.getByLabel("联系电话").fill("00000000000");
  const Day = await visitor.getByLabel("看房日期").inputValue();
  await visitor.getByRole("checkbox").check();
  await visitor.getByRole("button", { name: "提交预约" }).click();
  await visitor.getByText("预约已提交").waitFor();
  const form = {
    Token,
    Day,
    Slot: "下午",
    Phone: "00000000000",
    Visitor: "测试访客",
    Consent: true,
  };
  const duplicate = await b("listing-public/book", form);
  assert.match(duplicate.Receipt, /^[a-f0-9]{32}$/);
  await b("listing-public/cancel", { Token, Receipt: duplicate.Receipt });
  assert.equal((await a("state")).Viewings.length, 1);
  await visitor.reload();
  await visitor.getByRole("button", { name: "撤销本次提交" }).click();
  await visitor.getByText(/撤销请求已处理/).waitFor();
  assert.equal((await a("state")).Viewings?.length || 0, 0);
  const original = await b("listing-public/book", form);
  await b("listing-public/cancel", {
    Token: "a".repeat(32),
    Receipt: original.Receipt,
  });
  await b("listing-public/book", { ...form, Consent: false }, 422);
  await b("listing-public/book", { ...form, Day: "2000-01-01" }, 422);
  const latest = await a("state");
  assert.equal(latest.Viewings.length, 1);
  assert.deepEqual(await b("listing-public/show", { Token }), details);
  await b("register", credentials());
  await b("listing", { Op: "撤回", Token }, 422);
  await b(
    "listing",
    { Op: "处理预约", ID: latest.Viewings[0].ID, Status: "已联系" },
    422,
  );
  await page.reload();
  await click("查看预约");
  const [handled] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/api/v2/listing")),
    click("已联系"),
  ]);
  assert.equal(handled.status(), 200);
  assert.equal((await a("state")).Viewings[0].Status, "已联系");
  await a("listing", { Op: "撤回", Token });
  assert.equal((await a("state")).Viewings?.length || 0, 0);
  await b("listing-public/cancel", { Token, Receipt: original.Receipt });
  await b("listing-public/show", { Token }, 404);
  await b("listing-public/book", form, 404);
  await visitor.reload();
  await visitor.getByText("房源未发布或已下架").waitFor();
  const publish = { Op: "发布", Room: id, ...details };
  const fresh = (await a("listing", publish)).Listings[0].Token;
  assert.notEqual(Token, fresh);
  await b("listing-public/book", { ...form, Token: fresh });
  const visit = (await a("state")).Viewings[0];
  await a("listing", { Op: "处理预约", ID: visit.ID, Status: "已联系" });
  await a("listing", { Op: "处理预约", ID: visit.ID, Status: "已取消" });
  assert.equal((await a("state")).Viewings?.length || 0, 0);
  await b("listing-public/book", { ...form, Token: fresh });
  assert.equal((await a("state")).Viewings.length, 1);
  await b("listing-public/show", { Token }, 404);
  await a("save", { Op: "归档", ID: id, Revision: 1, Key: randomUUID() });
  await a("save", { Op: "恢复", ID: id, Revision: 2, Key: randomUUID() });
  assert.equal((await a("state")).Viewings?.length || 0, 0);
  await b("listing-public/show", { Token: fresh }, 404);
  const occupied = (await a("listing", publish)).Listings[0].Token;
  await b("listing-public/book", { ...form, Token: occupied });
  await a("save", {
    Op: "入住",
    Revision: 3,
    Key: randomUUID(),
    Lease: {
      Room: id,
      Start: "2026-01-01",
      End: "2026-02-01",
      Cycle: 1,
      Rent: 230000,
    },
    People: [{ Name: "私密住户" }],
  });
  await b("listing-public/show", { Token: occupied }, 404);
  assert.equal((await a("state")).Viewings?.length || 0, 0);
  await a("listing", publish, 422);
  assert.deepEqual(errors, []);
  console.log(
    "public field allowlist, poster, mobile booking, deduplication, isolation, removal, archive and move-in passed",
  );
} finally {
  await browser.close();
}
