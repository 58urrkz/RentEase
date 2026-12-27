import { createRequire } from "node:module";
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
try {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  page.setDefaultTimeout(10000);
  const Name = randomUUID(),
    Password = randomUUID(),
    next = randomUUID();
  const res = await page.request.post(base + "/api/v2/register", {
    headers: { "X-Rent": "1" },
    data: { Name, Password, Organization: "演示恢复" },
  });
  assert.equal(res.status(), 200);
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).last().click();
  const fill = (name, value) =>
    page.getByLabel(name, { exact: true }).fill(value);
  await page.goto(base + "/landlord");
  await click("更多");
  await click("设置");
  await click("管理密码恢复码");
  await fill("当前密码", Password);
  await click("生成新恢复码");
  const code = await page.locator(".recovery output").innerText();
  assert.equal(code.length, 64);
  await click("已保存并隐藏");
  await page.context().clearCookies();
  await page.reload();
  await click("忘记密码");
  await fill("找回账号", Name);
  await fill("一次性恢复码", code);
  await fill("新密码", next);
  await fill("确认新密码", next);
  await click("重置密码");
  await page.getByText("密码已重置，请重新登录并生成新的恢复码").waitFor();
  await fill("账号", Name);
  await fill("密码", next);
  await click("登录");
  await click("更多");
  await click("设置");
  await page.getByText("管理密码恢复码").waitFor();
  await click("注销账号");
  await fill("验证当前密码", next);
  await fill("请输入「注销账号」", "注销账号");
  await click("确认注销账号");
  await page.getByText("忘记密码", { exact: true }).waitFor();
  const check = await page.request.post(base + "/api/v2/login", {
    headers: { "X-Rent": "1" },
    data: { Name, Password: next },
  });
  assert.equal(check.status(), 422);
  console.log(
    "mobile recovery code issuance, reset and new password login passed",
  );
} finally {
  await browser.close();
}
