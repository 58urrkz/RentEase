import { createRequire } from "node:module";
const fromFrontend = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
);
const { chromium } = fromFrontend("playwright");
const Excel = fromFrontend("exceljs");
import assert from "node:assert/strict";

const browser = await chromium.launch({
  channel: process.env.BROWSER || "msedge",
  headless: true,
});
const page = await browser.newPage({
  ignoreHTTPSErrors: process.env.URL === "https://localhost:8443",
  viewport: { width: 1366, height: 920 },
});
page.on("pageerror", console.error);
page.on("response", async (r) => {
  if (r.status() >= 400 && r.status() != 401)
    console.error(r.url(), await r.text().catch(() => ""));
});
page.setDefaultTimeout(4500);
const click = (name) =>
  page.getByRole("button", { name, exact: true }).last().click();
const save = async () => {
  await click("预览并核对");
  await click("确认保存");
  await page.locator(".veil").last().waitFor({ state: "hidden" });
};
const close = () => page.locator(".panel>header button").last().click();
async function download(name, ext) {
  const [file] = await Promise.all([
    page.waitForEvent("download", { timeout: 15000 }),
    click(name),
  ]);
  assert(file.suggestedFilename().endsWith(ext));
  await file.saveAs(".local/output." + ext);
}
try {
  await page.goto(process.env.URL || "http://127.0.0.1:8090");
  await page.locator("input").first().fill("演示房东");
  await page.locator("input").nth(1).fill("ExampleRent2026");
  if (process.env.FIRST) {
    await click("首次使用 · 激活账号");
    await page.locator("input").nth(2).fill(process.env.FIRST);
    await click("激活并登录");
  } else await click("登录");
  await page.locator(".seg .chosen").waitFor();
  await page.evaluate(() => (localStorage.view = "立体"));
  await page.reload();
  await page.locator(".seg .chosen").waitFor();
  assert.equal(await page.locator(".seg .chosen").innerText(), "卡片");
  assert.equal(await page.locator(".seg button").count(), 2);
  assert.equal(await page.locator("input[type=range]").count(), 0);
  await click("管理房源");
  await click("公摊");
  assert.match(
    await page.getByLabel("上次抄表日").inputValue(),
    /^\d{4}-\d{2}-01$/,
  );
  await close();
  await download("下载 Excel 模板", "xlsx");
  await click("导入");
  const template = new Excel.Workbook();
  await template.xlsx.readFile(".local/output.xlsx");
  const imported = template.worksheets[0].addRow([
    "导入核对",
    "1",
    "101",
    "1200",
    "",
    "",
    "3",
    "1",
    "样例租客",
    "",
    "2026-01-01",
    "2099-01-01",
    "0",
    "0",
    "0",
    "错填",
  ]);
  const previewImport = async () => {
    await page
      .locator(".panel input[type=file]")
      .last()
      .setInputFiles({
        name: "样例.xlsx",
        mimeType:
          "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
      buffer: Buffer.from(await template.xlsx.writeBuffer()),
      });
    await click("预览并核对");
  };
  await previewImport();
  await page.getByText(/第 2 行期初欠款无效/).waitFor();
  imported.getCell(16).value = "21.50";
  imported.getCell(9).value = "";
  await previewImport();
  await page.getByText(/第 2 行有期初欠款/).waitFor();
  imported.getCell(9).value = "样例租客";
  await previewImport();
  await page.getByText(/期初欠款.*21\.5/).waitFor();
  await close();
  await close();
  assert.equal(
    await page
      .locator(".tools select option")
      .filter({ hasText: "导入核对" })
      .count(),
    0,
  );
  await click("添加房源");
  let building = "云栖公寓 " + Date.now().toString().slice(-5);
  await page.getByLabel("楼栋名称").fill(building);
  await page.getByLabel("月租").fill("1800");
  await save();
  await page.locator(".tools select").selectOption({ label: building });
  assert.equal(await page.locator(".room").count(), 12);
  for (const v of ["表格", "卡片"]) {
    await click(v);
    assert.equal(await page.locator(".room").count(), 12);
  }
  await page.locator(".room").first().click();
  await click("登记入住");
  await page.getByPlaceholder("姓名").fill("林小雨");
  await page.getByLabel("已收押金").fill("1800");
  await save();
  await page.setViewportSize({ width: 390, height: 844 });
  await click("批量操作与归档");
  await page.getByLabel("水表", { exact: true }).fill("21");
  await page.getByLabel("电表", { exact: true }).fill("1");
  await click("预览 1 间");
  await page.getByText("新增应收", { exact: false }).waitFor();
  await click("返回修改");
  await click("关闭");
  await page.setViewportSize({ width: 1366, height: 920 });
  for (const view of ["表格", "卡片"]) {
    await click(view);
    const txt = await page.locator(".room").first().innerText();
    assert(txt.includes("在租") && txt.includes("待收"));
  }
  await page.locator(".room").first().click();
  await page.locator(".panel .row").first().click();
  await click("预览合同");
  await download("Word", "docx");
  await page.pdf({ path: ".local/contract.pdf" });
  await close();
  await click("抄表");
  await page.getByLabel("水 · 累计读数").fill("20");
  await save();
  await page
    .locator(".el-message")
    .last()
    .waitFor({ state: "hidden", timeout: 8000 });
  await page.screenshot({ path: ".local/dashboard.png" });
  await click("账单");
  await download("Excel", "xlsx");
  const workbook = await new Excel.Workbook().xlsx.readFile(
    ".local/output.xlsx",
  );
  assert(
    workbook.worksheets[0]
      .getSheetValues()
      .some(
        (row) =>
          row?.[1]?.includes(building) &&
          row[3] === "水电" &&
          row[5] === 60 &&
          row[6] === 60,
      ),
  );
  await page
    .locator(".row")
    .filter({ hasText: building })
    .filter({ hasText: "水电" })
    .first()
    .click();
  await click("账单预览");
  assert(!(await page.locator("pre").innerText()).includes("林小雨"));
  await download("保存图片", "png");
  await page.pdf({ path: ".local/bill.pdf" });
  await close();
  await click("登记收款");
  await save();
  await page.reload();
  await page.getByRole("heading", { name: "我的房源" }).waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.locator(".tools select").selectOption({ label: building });
  await page.screenshot({ path: ".local/mobile.png" });
  await click("批量操作与归档");
  await click("出账");
  await click("全选");
  await click("预览 1 间");
  await page.getByText("新增应收", { exact: false }).waitFor();
  await click("返回修改");
  await click("调挂牌租金");
  await page.getByLabel(/新月租/).fill("1900");
  await click("全选");
  await click("预览 12 间");
  await click("确认提交");
  await page.locator(".batch").waitFor({ state: "hidden" });
  assert((await page.locator(".room").nth(1).innerText()).includes("1,900"));
  assert((await page.locator(".room").first().innerText()).includes("1,800"));
  assert(
    await page.evaluate(() => document.documentElement.scrollWidth <= 390),
  );
  await page.locator(".room").first().click();
  await page.locator(".panel .row").first().click();
  await click("退租");
  await save();
  assert.match(await page.locator(".room").first().innerText(), /空置/);
  console.log("browser smoke passed");
} catch (e) {
  console.error(e, (await page.locator("body").innerText()).slice(-500));
  process.exitCode = 1;
} finally {
  await browser.close();
}
