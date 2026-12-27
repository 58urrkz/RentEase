<script setup lang="ts">
import { ref, onMounted, onUnmounted } from "vue";
import type { Body, Result } from "../../types/ledger";
import { publicApi, ApiError, yuan } from "../../data";
import { MapPin, CalendarDays, CheckCircle2 } from "lucide-vue-next";
type Ad = Result<"listing-public/show">;
const ad = ref<Ad>(),
  waiting = ref(false),
  done = ref(false),
  error = ref("");
const Token = location.hash.slice(1);
const storageKey = "viewing:" + Token;
const receipt = ref("");
const cancelled = ref(false);
try {
  receipt.value = sessionStorage.getItem(storageKey) || "";
  done.value = Boolean(receipt.value);
} catch {
  /* Session storage may be disabled. */
}
function saveReceipt(value: string) {
  receipt.value = value;
  done.value = Boolean(value);
  try {
    if (value) sessionStorage.setItem(storageKey, value);
    else sessionStorage.removeItem(storageKey);
  } catch {
    /* The active page can still cancel. */
  }
}
const day = (n: number) =>
  new Date(Date.now() + 28800000 + n * 86400000).toISOString().slice(0, 10);
const booking = ref<
  Omit<Body<"listing-public/book">, "Token" | "Consent"> & { Consent: boolean }
>({
  Visitor: "",
  Phone: "",
  Day: day(1),
  Slot: "下午",
  Consent: false,
});
async function send(op: "book" | "cancel" | "show") {
  if (waiting.value) return;
  waiting.value = true;
  error.value = "";
  try {
    if (op === "book") {
      if (!booking.value.Consent) {
        error.value = "请确认同意使用本次预约信息";
        return;
      }
      const x = await publicApi("listing-public/book", {
        Token,
        ...booking.value,
        Consent: true,
      });
      saveReceipt(x.Receipt);
      cancelled.value = false;
      booking.value.Consent = false;
      booking.value.Visitor = booking.value.Phone = "";
    } else if (op === "cancel") {
      await publicApi("listing-public/cancel", {
        Token,
        Receipt: receipt.value,
      });
      saveReceipt("");
      cancelled.value = true;
    } else {
      const x = await publicApi("listing-public/show", { Token });
      ad.value = x;
      document.title = x.Title + " · 租易居";
    }
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) {
      ad.value = undefined;
      saveReceipt("");
    }
    error.value =
      e instanceof ApiError ? e.message : "暂时无法连接，请稍后重试";
  } finally {
    waiting.value = false;
  }
}
function reload() {
  location.reload();
}
function recheck() {
  if (!document.hidden) send("show");
}
onMounted(() => {
  window.addEventListener("hashchange", reload);
  document.addEventListener("visibilitychange", recheck);
  send("show");
});
onUnmounted(() => {
  window.removeEventListener("hashchange", reload);
  document.removeEventListener("visibilitychange", recheck);
});
</script>
<template>
  <div class="listing">
    <a href="/"><img src="/mark.svg" width="32" />租易居</a>
    <article v-if="ad">
      <small>房东发布</small>
      <h1>{{ ad.Title }}</h1>
      <div class="links"><MapPin />{{ ad.District }}</div>
      <h2>{{ yuan(ad.Rent) }} <small>/ 月</small></h2>
      <p>{{ ad.Description }}</p>
    </article>
    <p v-if="cancelled" role="status">
      本次提交的撤销请求已处理。重复提交不会影响首次预约。
    </p>
    <article v-if="done && ad">
      <h2 class="links"><CheckCircle2 />预约已提交</h2>
      <p>请等待房东联系确认时间。同一号码同一天仅保留第一次提交。</p>
      <p>请在首次提交的标签页撤销预约。关闭标签页后，请联系房东取消。</p>
      <button :disabled="waiting" @click="send('cancel')">撤销本次提交</button>
    </article>
    <article v-else-if="ad">
      <h2 class="links"><CalendarDays />预约看房</h2>
      <form @submit.prevent="send('book')">
        <label
          >称呼<input
            required
            v-model.trim="booking.Visitor"
            maxlength="40"
            autocomplete="name"
        /></label>
        <label
          >联系电话<input
            type="tel"
            required
            pattern="[0-9]{7,15}"
            v-model.trim="booking.Phone"
            autocomplete="tel"
        /></label>
        <label
          >看房日期（北京时间）<input
            type="date"
            required
            v-model="booking.Day"
            :min="day(0)"
            :max="day(30)"
        /></label>
        <label
          >时段<select v-model="booking.Slot">
            <option>上午</option>
            <option>下午</option>
            <option>晚上</option>
          </select></label
        >
        <small
          >预约取消或房源下架后，系统会删除本次预约。其余预约保留至看房日结束后
          7 天（北京时间），到期隐藏并定时清理。历史备份按独立周期保留。</small
        >
        <label class="consent"
          ><input
            type="checkbox"
            required
            v-model="booking.Consent"
          />同意将称呼和电话提供给房东，仅用于看房联系</label
        >
        <button class="primary" :disabled="waiting">提交预约</button>
      </form>
    </article>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="waiting">正在加载…</p>
  </div>
</template>
<style scoped>
.listing {
  max-width: 630px;
  margin: auto;
  padding: 28px 18px 64px;
  overflow-wrap: anywhere;
}
.listing a,
.links,
.consent {
  display: flex;
  align-items: center;
  gap: 9px;
}
.listing a {
  text-decoration: none;
  color: var(--ink);
  font-size: 20px;
  font-weight: 600;
}
.listing article {
  background: var(--paper);
  border-radius: 22px;
  padding: 24px;
  margin-top: 20px;
}
.listing h1 {
  font-size: 30px;
  line-height: 1.3;
  margin: 10px 0;
}
.listing p {
  white-space: pre-wrap;
  line-height: 1.8;
}
.listing h2 {
  color: var(--accent);
  font-size: 23px;
}
.listing .consent input {
  width: 18px;
  height: 18px;
  flex: none;
}
</style>
