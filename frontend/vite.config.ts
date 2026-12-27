import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import localMeterOCR from "./ocr-assets.mjs";
import releaseArchive from "./release-archive.mjs";
export default defineConfig({
  plugins: [vue(), localMeterOCR, releaseArchive],
  server: { proxy: { "/api": "http://127.0.0.1:8090" } },
});
