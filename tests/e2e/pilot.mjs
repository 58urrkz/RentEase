import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { platformURL } from "../target.mjs";

const { chromium } = createRequire(new URL("../../frontend/package.json", import.meta.url))("playwright");
const browser = await chromium.launch({ channel: process.env.BROWSER || "msedge" });
try {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  await page.goto(new URL("../../docs/房东试用卡.html", import.meta.url).href);
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  assert.equal(await page.locator("section").count(), 2);
  const samples = await page.locator("section").first().locator("tr:has(td)").evaluateAll(
    (rows) => rows.map((row) => Array.from(row.cells).slice(1, 4).map(
      (cell) => cell.innerText.replaceAll(",", ""))),
  );
  assert.equal(samples.length, 3);
  const answers = [195600, 130800, 159750];
  const card = await page.locator("section").last().locator("aside").innerText();
  for (const amount of answers) assert(card.includes((amount / 100).toLocaleString("en-US")));
  const pdf = await page.pdf({ preferCSSPageSize: true, printBackground: true });
  assert.equal(pdf.toString("latin1").match(/\/Type\s*\/Page\b/g)?.length, 2);
  await page.goto(platformURL + "/trial");
  async function submit(text) {
    const [res] = await Promise.all([
      page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v2/trial"),
      page.getByRole("button", { name: text }).click(),
    ]);
    assert.equal(res.status(), 200);
    return res.json();
  }
  for (const [i, sample] of samples.entries()) {
    for (const [j, value] of sample.entries()) await page.locator("form input").nth(j).fill(value);
    const result = await submit("生成示例账单");
    assert.equal(result.Total, answers[i]);
    assert.equal(result.Due, answers[i]);
  }
  const paid = await submit("模拟全额收款");
  assert.equal(paid.Received, answers[2]);
  assert.equal(paid.Due, 0);
  await page.getByText(/已结清 · 实收/).waitFor();
  console.log("Pilot handout: mobile layout, two print pages, three bill totals and receipt passed.");
} finally {
  await browser.close();
}
