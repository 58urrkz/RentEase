<script setup lang="ts">
import { computed, ref } from "vue";
import { db, api, active, guard, busy, yuan, fen, saveFile } from "../data";
import QrcodeVue from "qrcode.vue";
import { ElMessage } from "element-plus";
const props = defineProps<{ room: { ID: string } }>();
function handleVisit(ID: string, Status: "已取消" | "已联系") {
  if (
    Status === "已取消" &&
    !confirm("取消后将无法再查看该访客的联系方式，确定取消？")
  )
    return;
  return guard(() => api("listing", { Op: "处理预约", ID, Status }));
}
const ad = computed(() =>
  db.value.Listings?.find((x) => x.Room === props.room.ID),
);
const visits = computed(() =>
  db.value.Viewings?.filter((x) => x.Room === props.room.ID),
);
const link = computed(() => location.origin + "/listing#" + ad.value?.Token);
const title = ref(""),
  district = ref(""),
  description = ref(""),
  rent = ref(""),
  poster = ref<HTMLElement>();
function publish() {
  guard(async () => {
    const Rent = fen(rent.value);
    if (
      !confirm(
        "确认公开以下信息？\n" +
          [
            title.value,
            district.value,
            yuan(Rent) + " / 月",
            description.value,
          ].join("\n"),
      )
    )
      return;
    await api("listing", {
      Op: "发布",
      Room: props.room.ID,
      Title: title.value,
      District: district.value,
      Description: description.value,
      Rent,
    });
  });
}
function remove() {
  const Token = ad.value?.Token;
  if (!Token) return;
  if (
    confirm(
      "撤回后，分享链接和海报二维码将失效。已下载的海报仍会保留公开文字。",
    )
  )
    guard(() =>
      api("listing", {
        Op: "撤回",
        Token,
      }),
    );
}
async function copy() {
  try {
    await navigator.clipboard.writeText(link.value);
    ElMessage.success("链接已复制");
  } catch {
    window.prompt("请复制链接", link.value);
  }
}
function download() {
  guard(async () => {
    const target = poster.value;
    if (!target) throw Error("海报尚未生成");
    const canvas = await (
      await import("html2canvas")
    ).default(target, { scale: 3, backgroundColor: "#fff" });
    canvas.toBlob((b) => {
      if (b) saveFile(b, "租易居招租海报.png");
    });
  });
}
</script>
<template>
  <details
    v-if="!active(room) || visits?.length"
    class="manage"
    :open="visits?.some((v) => v.Status === '待联系')"
  >
    <summary>招租与预约{{ ad ? " · 已发布" : "" }}</summary>
    <template v-if="ad">
      <div class="poster" ref="poster">
        <b>租易居　/　房东招租</b>
        <h2>{{ ad.Title }}</h2>
        <div>{{ ad.District }}</div>
        <strong>{{ yuan(ad.Rent) }} / 月</strong>
        <p>{{ ad.Description }}</p>
        <QrcodeVue class="qr" :value="link" :size="492" :margin="4" level="M" />
        <div>扫码查看详情并预约看房</div>
      </div>
      <div class="actions">
        <a :href="link" target="_blank" rel="noreferrer">查看公开页</a>
        <button @click="copy">复制链接</button>
        <button @click="download" :disabled="busy">下载海报</button>
        <button @click="remove" :disabled="busy">撤回发布</button>
      </div>
      <small
        >本机地址仅在当前电脑有效。撤回、归档或入住会关闭招租并清除新预约。联系方式在看房日结束后保留
        7 天。</small
      >
    </template>
    <form v-else-if="!active(room)" @submit.prevent="publish">
      <p>
        以下内容将出现在公开页和海报上，请勿填写门牌号、住户信息或内部账务。
      </p>
      <label
        >招租标题<input
          required
          maxlength="60"
          v-model.trim="title"
          placeholder="例如 朝南一居，近地铁"
      /></label>
      <label
        >公开位置<input
          required
          maxlength="80"
          v-model.trim="district"
          placeholder="商圈或片区"
      /></label>
      <label
        >公开月租（元）<input required inputmode="decimal" v-model="rent"
      /></label>
      <label
        >房源说明<textarea
          maxlength="600"
          v-model.trim="description"
        ></textarea>
      </label>
      <button class="primary" :disabled="busy">发布招租</button>
    </form>
    <article v-for="v in visits" :key="v.ID">
      <b>{{ v.Visitor }} · {{ v.Phone }}</b>
      <p>{{ v.Day }} {{ v.Slot }} · {{ v.Status }}</p>
      <div class="actions">
        <button
          v-for="Status in v.Status === '待联系'
            ? (['已联系', '已取消'] as const)
            : (['已取消'] as const)"
          :disabled="busy"
          @click="handleVisit(v.ID, Status)"
        >
          {{ Status }}
        </button>
      </div>
    </article>
  </details>
</template>
<style scoped>
.manage {
  margin: 16px 0;
  overflow-wrap: anywhere;
}
summary {
  cursor: pointer;
  font-weight: 600;
  padding: 12px 0;
}
.actions {
  flex-wrap: wrap;
}
.poster {
  max-width: 420px;
  padding: 28px;
  margin: 14px auto;
  border-radius: 18px;
  background: linear-gradient(155deg, #e8f4ff, #fff 65%);
  color: #163150;
  border: 1px solid #dce8f5;
  text-align: center;
}
.poster h2 {
  font-size: 28px;
  line-height: 1.3;
  color: #10253e;
}
.poster b,
.poster strong {
  color: #0066ca;
}
.poster strong {
  display: block;
  margin: 18px 0;
  font-size: 24px;
}
.poster p {
  white-space: pre-wrap;
  text-align: center;
}
.poster :deep(canvas) {
  width: 164px !important;
  height: 164px !important;
  max-width: 100%;
}
</style>
