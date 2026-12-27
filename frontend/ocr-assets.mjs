import { readFileSync } from "node:fs";
const assets = new Map([
  ["worker.min.js", "tesseract.js/dist/worker.min.js"],
  [
    "eng.traineddata.gz",
    "@tesseract.js-data/eng/4.0.0_best_int/eng.traineddata.gz",
  ],
  ...["tesseract-core-lstm.wasm.js", "tesseract-core-simd-lstm.wasm.js"].map(
    (name) => [name, "tesseract.js-core/" + name],
  ),
  ["core-license.txt", "tesseract.js-core/LICENSE"],
  ["worker-license.txt", "tesseract.js/LICENSE.md"],
]);
function read(path) {
  return readFileSync(new URL("./node_modules/" + path, import.meta.url));
}
export default {
  name: "local-meter-ocr",
  generateBundle() {
    for (const [name, path] of assets)
      this.emitFile({
        type: "asset",
        fileName: "ocr/" + name,
        source: read(path),
      });
  },
  configureServer(server) {
    server.middlewares.use("/ocr", (req, res, next) => {
      const name = req.url.slice(1).split("?")[0];
      if (!assets.has(name)) return next();
      res.setHeader(
        "Content-Type",
        name.endsWith(".js")
          ? "application/javascript"
          : "application/octet-stream",
      );
      res.end(read(assets.get(name)));
    });
  },
};
