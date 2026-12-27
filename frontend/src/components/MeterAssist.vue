<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import { db, qty } from "../data";
import type { Worker } from "tesseract.js";
const props = defineProps<{
  lease: string;
  previous: { Water: number; Power: number };
}>();
const emit = defineEmits<{ apply: [key: "W" | "P", reading: number] }>();
const type = ref<"W" | "P">("W"),
  photo = ref(""),
  result = ref(""),
  error = ref(""),
  working = ref(false),
  confidence = ref(0);
const devices = computed(
  () => db.value.Devices?.filter((d) => d.Lease === props.lease) || [],
);
let worker: Worker,
  closed = false;
function reset() {
  if (photo.value) URL.revokeObjectURL(photo.value);
  photo.value = result.value = error.value = "";
}
onUnmounted(() => {
  closed = true;
  reset();
  worker?.terminate();
});
async function recognize(event: Event) {
  const field = event.target as HTMLInputElement;
  const f = field.files?.[0];
  field.value = "";
  if (!f) return;
  reset();
  if (
    f.size > 10 * 1024 * 1024 ||
    !["image/png", "image/jpeg", "image/webp"].includes(f.type)
  ) {
    error.value = "请使用 10 MB 以内的 JPG、PNG 或 WebP 表照";
    return;
  }
  working.value = true;
  photo.value = URL.createObjectURL(f);
  try {
    const image = new Image();
    image.src = photo.value;
    await image.decode();
    if (closed) return;
    const scale = Math.min(3, 1400 / Math.max(image.width, image.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(image.width * scale);
    canvas.height = Math.round(image.height * scale);
    const ctx = canvas.getContext("2d");
    if (!ctx) throw Error("当前设备无法读取图片，请手动填写读数");
    ctx.fillStyle = "white";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.filter = "grayscale(1) contrast(1.4)";
    ctx.drawImage(image, 0, 0, canvas.width, canvas.height);
    const { createWorker, OEM, PSM } = await import("tesseract.js");
    if (!worker) {
      const base = location.origin + "/ocr";
      worker = await createWorker("eng", OEM.LSTM_ONLY, {
        workerPath: base + "/worker.min.js",
        workerBlobURL: false,
        langPath: base,
        corePath: base,
        cacheMethod: "none",
        errorHandler: () => {
          error.value = "识别引擎不可用，请手动录入";
        },
      });
      if (closed) {
        await worker.terminate();
        return;
      }
      await worker.setParameters({
        tessedit_char_whitelist: "0123456789.",
        tessedit_pageseg_mode: PSM.SINGLE_LINE,
      });
    }
    const { data } = await worker.recognize(canvas);
    const text = data.text.trim();
    if (!/^[0-9]{1,10}(?:\.[0-9]{1,3})?$/.test(text) || Number(text) > 1000000)
      throw Error();
    confidence.value = Math.round(data.confidence);
    result.value = text;
  } catch {
    error.value = "无法可靠读取，请裁剪至单行数字后重试，或手动录入";
  } finally {
    working.value = false;
  }
}
function accept(k: "W" | "P", reading: string, when?: number) {
  error.value = "";
  const n = qty(reading);
  if (when && Date.now() - when * 1000 > 86400000) {
    error.value = "读数已超过 24 小时，请手动核对";
    return;
  }
  if (n < (k === "W" ? props.previous.Water : props.previous.Power)) {
    error.value = "读数低于上期，请核对或登记换表";
    return;
  }
  emit("apply", k, n / 1000);
  if (!when) reset();
}
</script>
<template>
  <details class="assist">
    <summary>拍照识别与设备读数</summary>
    <p>仅在本机识别。请裁剪到单行数字，核对小数点和单位后再填入。</p>
    <label
      >表计类型<select :disabled="working" v-model="type" @change="reset">
        <option value="W">水表（吨）</option>
        <option value="P">电表（度）</option>
      </select></label
    >
    <label
      >上传表照<input
        :disabled="working"
        type="file"
        accept="image/jpeg,image/png,image/webp"
        @change="recognize"
    /></label>
    <img v-if="photo" :src="photo" alt="待读取的表照" />
    <p v-if="working">正在本机识别…</p>
    <article v-if="result">
      <strong>识别读数 {{ result }}</strong>
      <p>
        识别置信度 {{ confidence }}% ·
        {{ confidence < 80 ? "置信度较低，请仔细核实" : "请比对原图" }}
      </p>
      <button type="button" @click="accept(type, result)">
        核对后填入{{ type === "W" ? "水表" : "电表" }}
      </button>
    </article>
    <article v-for="d in devices" :key="d.ID">
      <b>{{ d.Kind }} · {{ d.Observed ? d.Reading / 1000 : "暂无上报" }}</b>
      <p v-if="d.Observed">
        {{ new Date(d.Observed * 1000).toLocaleString() }}
      </p>
      <button
        v-if="d.Observed && Date.now() - d.Observed * 1000 <= 86400000"
        type="button"
        @click="
          accept(
            d.Kind === '水表' ? 'W' : 'P',
            String(d.Reading / 1000),
            d.Observed,
          )
        "
      >
        核对后采用{{ d.Kind }}读数
      </button>
      <p v-else>设备暂无近期数据，可手动录入。</p>
    </article>
    <p v-if="error" role="alert">{{ error }}</p>
  </details>
</template>
<style scoped>
.assist {
  padding: 14px;
  background: var(--bg);
  border-radius: 14px;
}
summary {
  cursor: pointer;
  color: var(--accent);
  font-weight: 600;
}
img {
  width: 100%;
  max-height: 160px;
  object-fit: contain;
}
button {
  color: var(--accent);
}
</style>
