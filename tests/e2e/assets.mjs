import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
const { chromium } = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
)("playwright");
const url = process.env.URL || "http://127.0.0.1:8095";
const archive = fileURLToPath(new URL("../../frontend/dist.tar", import.meta.url));
const files = execFileSync("tar", ["-tf", archive], { encoding: "utf8" })
  .trim().split(/\r?\n/).map((name) => name.replace(/^\.\//, ""));
assert.equal(files.length, new Set(files).size);
for (const file of ["index.html", "mark.svg", "manifest.webmanifest", "sw.js",
  "ocr/worker.min.js", "ocr/eng.traineddata.gz", "ocr/tesseract-core-lstm.wasm.js"]) {
  assert(files.includes(file), "Missing archive member " + file);
}
const routes = {
  "/": "PublicSite",
  "/tenant": "ResidentView",
  "/admin": "Operations",
  "/listing": "ListingView",
  "/landlord": "App",
};
function matches(file, name) {
  return file.startsWith("assets/" + name + "-") && file.endsWith(".js");
}
for (const name of [...Object.values(routes), "exceljs.min"]) {
  assert.equal(files.filter((file) => matches(file, name)).length, 1, name);
}
const browser = await chromium.launch({
  channel: process.env.BROWSER || "msedge",
  headless: true,
});
try {
  for (const [path, expected] of Object.entries(routes)) {
    const page = await browser.newPage({ serviceWorkers: "block" });
    page.setDefaultTimeout(10000);
    const response = await page.goto(url + path, { waitUntil: "networkidle" });
    assert.equal(response.status(), 200);
    assert.equal(response.headers()["cache-control"], "no-cache");
    await page.locator("#app > *").first().waitFor({ state: "attached" });
    const scripts = await page.evaluate(() =>
      performance.getEntriesByType("resource")
        .filter((r) => r.name.endsWith(".js") && r.name.includes("/assets/"))
        .map((r) => new URL(r.name).pathname.slice(1)),
    );
    for (const script of scripts) assert(files.includes(script), script);
    for (const name of Object.values(routes)) {
      assert.equal(scripts.some((file) => matches(file, name)), name === expected, path + " " + name);
    }
    assert(!scripts.some((file) => matches(file, "exceljs.min")));
    const js = scripts.find((file) => matches(file, expected));
    const asset = await page.request.head(url + "/" + js);
    assert.equal(asset.status(), 200);
    assert.match(asset.headers()["cache-control"], /immutable/);
    await page.close();
  }
  const page = await browser.newPage({ serviceWorkers: "block" });
  page.setDefaultTimeout(10000);
  // Keep both modulepreload and the actual module request unavailable.
  const chunk = "**/assets/App-*.js";
  await page.route(chunk, (route) => route.abort());
  await page.goto(url + "/landlord");
  await page.getByRole("alert").filter({ hasText: "未能加载" }).waitFor();
  await page.unroute(chunk);
  await page.getByRole("button", { name: "重新加载" }).click();
  await page.locator("#app form").first().waitFor();
  assert.equal(await page.locator("#asset-alert").count(), 0);
  await page.close();
  console.log("Release contents, five isolated page bundles, cache headers and manual reload passed.");
} finally {
  await browser.close();
}
