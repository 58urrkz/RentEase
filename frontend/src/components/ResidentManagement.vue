<script setup lang="ts">
import { ref, computed } from "vue";
import QrcodeVue from "qrcode.vue";
import { api, guard, db, person, yuan, saveFile, busy } from "../data";
import type { Lease, Schema } from "../types/ledger";
const props = defineProps<{ lease: Lease }>();
const code = ref(""),
  who = ref("");
const url = computed(() => location.origin + "/tenant#" + code.value);
const requests = computed(
  () => db.value.Requests?.filter((r) => r.Lease === props.lease.ID) || [],
);
const binding = (id: string) =>
  db.value.Bindings?.find((b) => b.Lease === props.lease.ID && b.Tenant === id);
function invite(Tenant: string, remove = false) {
  if (
    remove &&
    !confirm("撤销邀请或解除绑定后，该租客无法再查询本租约。确定继续？")
  )
    return;
  guard(async () => {
    const result = await api(remove ? "unlink" : "resident-invite", {
      Tenant,
      Lease: props.lease.ID,
    });
    who.value = Tenant;
    code.value = result.Invite;
    result.Invite = "";
  });
}
function review(r: Schema["ResidentRequest"], Approve: boolean) {
  const Reply = prompt(
    Approve && r.Kind === "缴费"
      ? "确认已实际收到 " +
          yuan(r.Amount) +
          "？确认后记入收款流水。可填写回复。"
      : "填写给租客的回复",
  );
  if (Reply !== null) guard(() => api("review", { Approve, Reply, ID: r.ID }));
}
function download(id: string) {
  guard(async () => {
    const blob = await api(`proof?id=${id}`, {}, "blob");
    saveFile(blob, "缴费凭证." + blob.type.split("/")[1]);
  });
}
</script>
<template>
  <h3>租客服务</h3>
  <header v-for="id in lease.People">
    <b>{{ person(id)?.Name }}</b>
    <button
      :disabled="busy"
      v-if="!lease.Closed && !binding(id)?.Bound"
      @click="invite(id)"
    >
      {{ binding(id) ? "重新邀请" : "邀请租客" }}
    </button>
    <button :disabled="busy" v-if="binding(id)" @click="invite(id, true)">
      {{ binding(id)?.Bound ? "解除绑定" : "撤销邀请" }}
    </button>
  </header>
  <article v-if="code">
    <p>仅交给 {{ person(who)?.Name }} 本人，24 小时内可用一次。</p>
    <QrcodeVue :value="url" :size="164" :margin="3" />
    <p>
      <code>{{ code }}</code>
    </p>
    <a :href="url" target="_blank" rel="noreferrer">打开租客邀请</a>
    <button @click="code = ''">隐藏邀请</button>
  </article>
  <article v-for="r in requests" :key="r.ID">
    <header>
      {{ person(r.Tenant)?.Name }} · {{ r.Kind }}
      {{ r.Amount ? yuan(r.Amount) : "" }}<b>{{ r.Status }}</b>
    </header>
    <p>{{ r.Note }}</p>
    <p v-if="r.Reply">{{ r.Reply }}</p>
    <small>{{ r.Created }}</small>
    <div class="actions">
      <button v-if="r.Kind === '缴费'" @click="download(r.ID)">下载凭证</button>
      <template v-if="r.Status === '待处理'"
        ><button :disabled="busy" @click="review(r, true)">
          {{ r.Kind === "缴费" ? "确认到账" : "受理" }}</button
        ><button :disabled="busy" @click="review(r, false)">
          拒绝
        </button></template
      >
    </div>
  </article>
</template>
<style scoped>
article {
  overflow-wrap: anywhere;
}
header {
  flex-wrap: wrap;
}
</style>
