import { createRequire } from "node:module";
const fromFrontend=createRequire(new URL("../../frontend/package.json",import.meta.url))
const {chromium}=fromFrontend("playwright")
const Excel=fromFrontend("exceljs")
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "msedge", headless: true });
const page = await browser.newPage({ ignoreHTTPSErrors: true });
page.setDefaultTimeout(6500);
const click = async (name) =>
  page.getByRole("button", { name, exact: true }).last().click();
const building = "海棠里" + String(Date.now()).slice(-6);
try {
  await page.goto("https://localhost:8443");
  await page.locator("input").first().fill("演示房东");
  await page.locator("input").nth(1).fill("ExampleRent2026");
  await click("登录");
  await click("管理房源");
  const [out] = await Promise.all([
    page.waitForEvent("download"),
    click("下载 Excel 模板"),
  ]);
  const wb = new Excel.Workbook();
  await wb.xlsx.readFile(await out.path());
  wb.worksheets[0].addRow([
    building,
    "1",
    "101",
    1800,
    40,
    "两室",
    "3",
    "0.8",
    "赵宁",
    "123456",
    "2026-12-01",
    "2027-12-01",
    1800,
    200,
    500,
    300,
  ]);
  wb.worksheets[1].addRow([building, "101", "2026-11-01", "历史水费", 60, 40]);
  await click("导入");
  await page
    .locator("input[type=file]")
    .last()
    .setInputFiles({
      name: "house.xlsx",
      mimeType:
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
      buffer: Buffer.from(await wb.xlsx.writeBuffer()),
    });
  await click("预览并核对");
  await click("确认保存");
  await page.locator(".tools select").selectOption({ label: building });
  assert.match(await page.locator(".room").first().innerText(), /2,120/);
  await page.locator(".room").first().click();
  await page.getByText("表照与附件").first().click();
  await page
    .locator("input[type=file]")
    .last()
    .setInputFiles(".local/output.png");
  await page.getByText("output.png").waitFor();
  console.log("Excel and meter attachment passed");
} finally {
  await browser.close();
}
