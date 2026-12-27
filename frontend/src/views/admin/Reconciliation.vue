<script setup lang="ts">
import { nextTick, onMounted, ref, shallowRef, watch } from "vue";
import { api, ApiError, busy, guard, yuan } from "../../data";
import type { Schema } from "../../types/ledger";
import {
  compareStatements,
  differencesCSV,
  parseStatement,
  statementCSV,
} from "../../utils/statement";

const props = defineProps<{ daily: boolean; info: Schema["Commerce"] }>();
const emit = defineEmits<{ expired: [] }>();
const id = ref(""),
  issuesOnly = ref(true);
const report = shallowRef<Schema["Reconciliation"]>();
const problem = ref("");
const day = ref(new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10));
const comparison = shallowRef<ReturnType<typeof compareStatements>>();
const upload = ref<HTMLInputElement>();
const errorAmount = (n?: number) => (n == null ? "无记录" : yuan(n));

function run(fn: () => Promise<void>) {
  return guard(async () => {
    problem.value = "";
    try {
      await fn();
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) emit("expired");
      else
        problem.value = e instanceof Error ? e.message : "对账失败，请重试。";
    }
  });
}
function lookup(Page = 1) {
  return run(async () => {
    report.value = undefined;
    report.value = await api(
      "admin/reconcile",
      {
        ID: id.value,
        Page,
        IssuesOnly: issuesOnly.value && !id.value,
      },
      "single",
    );
  });
}
function filter(only: boolean) {
  id.value = "";
  issuesOnly.value = only;
  lookup();
}
function download(name: string, text: string) {
  const url = URL.createObjectURL(
    new Blob(["\uFEFF", text], { type: "text/csv;charset=utf-8" }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = name + ".csv";
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}
async function compare(file: File) {
  comparison.value = undefined;
  if (file.size > 2 * 1024 * 1024) throw new Error("文件大小不能超过 2 MB。");
  const data = await file.arrayBuffer();
  let text: string;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(data);
  } catch {
    throw new Error("请使用 UTF-8 编码的 CSV 文件。");
  }
  const rows = parseStatement(text, day.value);
  // Fetch a new server snapshot on every comparison. No file content is sent.
  const result = await api("admin/statement", { Day: day.value }, "single");
  comparison.value = compareStatements(result.Items ?? [], rows);
}
function selectFile() {
  const file = upload.value?.files?.[0];
  if (!file || !upload.value) return;
  upload.value.value = "";
  run(() => compare(file));
}
function exportDay() {
  run(async () => {
    const result = await api("admin/statement", { Day: day.value }, "single");
    download(
      "平台订阅流水-" + day.value,
      statementCSV(result.Day, result.Items ?? []),
    );
  });
}
function reset() {
  problem.value = "";
  comparison.value = undefined;
  report.value = undefined;
}
watch(day, reset);
watch(id, () => {
  report.value = undefined;
  problem.value = "";
});
watch(
  () => props.info,
  async () => {
    reset();
    // The parent refresh holds the shared request guard until this update.
    await nextTick();
    if (!props.daily) lookup();
  },
);
onMounted(() => {
  if (!props.daily) lookup();
});
</script>

<template>
  <section>
    <p v-if="problem" role="alert">{{ problem }}</p>
    <template v-if="!daily">
      <p>逐笔核对全部订阅订单的支付和退款。总差额为零时仍可能存在错账。</p>
      <form class="actions" @submit.prevent="lookup()">
        <input
          v-model.trim="id"
          :disabled="busy"
          aria-label="对账订单号"
          placeholder="输入完整订单号"
        />
        <button class="primary" :disabled="busy">核对订单</button>
        <button
          type="button"
          :class="{ on: issuesOnly && !id }"
          :disabled="busy"
          @click="filter(true)"
        >
          只看异常
        </button>
        <button
          type="button"
          :class="{ on: !issuesOnly && !id }"
          :disabled="busy"
          @click="filter(false)"
        >
          全部订单
        </button>
      </form>
      <template v-if="report">
        <p role="status">
          已核对 {{ report.Checked }} 笔订单 · 异常 {{ report.Problems }} 笔
        </p>
        <article v-if="!report.Total">
          {{
            id
              ? "未找到该订单"
              : report.Checked
                ? "本次核对未发现差异"
                : "暂无订阅订单"
          }}
        </article>
        <article v-for="row in report.Items" :key="row.ID">
          <header>
            <b :class="{ issue: row.Issue }"
              >{{ row.Issue || "一致" }} · {{ row.Status }}</b
            >
            <small>{{ row.Created }} UTC</small>
          </header>
          <p>订单 {{ row.ID }}</p>
          <p>
            订单金额 {{ yuan(row.Amount) }} · 支付 {{ yuan(row.Paid) }} · 退款
            {{ yuan(row.Refunded) }} · 净差额 {{ yuan(row.Difference) }}
          </p>
          <details>
            <summary>核查流水</summary>
            <p>组织 {{ row.Org }}</p>
            <p>支付流水 {{ row.PaymentID || "无" }}</p>
            <p>退款流水 {{ row.RefundID || "无" }}</p>
            <p v-if="row.OtherCount">未知类型流水 {{ row.OtherCount }} 条</p>
          </details>
        </article>
        <div v-if="report.Total > report.Size" class="actions">
          <button
            :disabled="busy || report.Page <= 1"
            @click="lookup(report.Page - 1)"
          >
            上一页
          </button>
          <small
            >第 {{ report.Page }} /
            {{ Math.ceil(report.Total / report.Size) }} 页</small
          >
          <button
            :disabled="busy || report.Page * report.Size >= report.Total"
            @click="lookup(report.Page + 1)"
          >
            下一页
          </button>
        </div>
      </template>
    </template>
    <template v-else>
      <article>
        <header>
          <b>账单文件比对</b>
          <label
            >对账日（北京时间）<input
              type="date"
              v-model="day"
              :disabled="busy"
          /></label>
        </header>
        <p>
          按每笔支付或退款的发生日核对。只使用平台订单号、日期、类型和金额，文件在本机比对，不上传。结果仅说明文件与平台记录是否相符。
        </p>
        <p>
          使用 UTF-8 CSV，最多 10000 条、2
          MB。金额用整数分，支付为正，退款为负。请勿包含姓名、手机号或卡号。
        </p>
        <div class="actions">
          <button
            class="primary"
            :disabled="busy || !day"
            @click="upload?.click()"
          >
            选择账单比对
          </button>
          <input
            ref="upload"
            type="file"
            hidden
            aria-label="选择对账文件"
            accept=".csv"
            @change="selectFile"
          />
          <button
            :disabled="busy"
            @click="download('订阅对账模板', statementCSV(day, []))"
          >
            下载空白模板
          </button>
          <button :disabled="busy || !day" @click="exportDay">
            导出平台流水
          </button>
        </div>
      </article>
      <template v-if="comparison">
        <article>
          <header>
            <b role="status"
              >一致 {{ comparison.matched }} 笔 · 差异
              {{ comparison.differences.length }} 笔</b
            >
            <button
              v-if="comparison.differences.length"
              @click="
                download(
                  '订阅对账差异-' + day,
                  differencesCSV(day, comparison.differences),
                )
              "
            >
              下载差异明细
            </button>
          </header>
          <p>
            平台净额 {{ yuan(comparison.platformNet) }} · 文件净额
            {{ yuan(comparison.fileNet) }} · 净差额
            {{ yuan(comparison.platformNet - comparison.fileNet) }}
          </p>
          <small v-if="!comparison.matched && !comparison.differences.length"
            >当日两边均无流水</small
          >
          <small v-if="comparison.differences.length > 20"
            >仅预览前 20 笔，请下载完整差异明细。</small
          >
        </article>
        <article
          v-for="line in comparison.differences.slice(0, 20)"
          :key="line.Order + line.Kind"
        >
          <b class="issue">{{ line.Issue }} · {{ line.Kind }}</b>
          <p>订单 {{ line.Order }}</p>
          <small
            >平台 {{ errorAmount(line.Local) }} · 文件
            {{ errorAmount(line.File) }}</small
          >
        </article>
      </template>
    </template>
  </section>
</template>

<style scoped>
section {
  margin: 18px 0;
}
.actions,
header {
  flex-wrap: wrap;
}
form input {
  flex: 1 1 260px;
  min-width: 0;
}
article {
  overflow-wrap: anywhere;
}
.issue,
[role="alert"] {
  color: var(--danger, #c44c35);
}
summary {
  cursor: pointer;
  font-size: 13px;
  color: var(--accent);
}
</style>
