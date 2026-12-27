<script setup lang="ts">
import { computed, ref } from "vue";
import { api, guard, busy, db } from "../data";
const props = defineProps<{ lease: string }>();
const key = ref(""),
  type = ref("");
const endpoint = location.origin + "/api/v2/device/report";
const devices = computed(
  () => db.value.Devices?.filter((d) => d.Lease === props.lease) || [],
);
function bind(Kind: "水表" | "电表") {
  guard(async () => {
    const result = await api("device", {
      Op: "绑定",
      Lease: props.lease,
      Kind,
    });
    type.value = Kind;
    key.value = result.DeviceSecret ?? "";
    delete result.DeviceSecret;
  });
}
function remove(ID: string) {
  if (confirm("解除后原设备密钥立即失效，已出账记录保留。"))
    guard(async () => {
      await api("device", { Op: "解除", ID });
      key.value = "";
    });
}
</script>
<template>
  <details class="devices">
    <summary>智能表计 · 已绑定 {{ devices.length }} 台</summary>
    <p>每份租约可接入一台水表和一台电表。读数需要人工核对后才会计费。</p>
    <header v-for="d in devices" :key="d.ID">
      <b>{{ d.Kind }}</b><span>{{
        d.Observed
          ? d.Reading / 1000 +
            " · " +
            new Date(d.Observed * 1000).toLocaleString()
          : "等待上报"
      }}</span>
      <button :disabled="busy" @click="remove(d.ID)">解除绑定</button>
    </header>
    <div class="actions">
      <template v-for="kind in ['水表', '电表'] as const"
        ><button
          v-if="!devices.some((d) => d.Kind === kind)"
          :disabled="busy"
          @click="bind(kind)"
        >
          绑定{{ kind }}
        </button></template
      >
    </div>
    <article v-if="key">
      <b>{{ type }}密钥仅显示一次</b>
      <p>请私下配置给设备，丢失后需解除并重新绑定。</p>
      <code>{{ key }}</code>
      <p>上报地址</p>
      <code>{{ endpoint }}</code>
      <button @click="key = ''">已保存，隐藏密钥</button>
    </article>
  </details>
</template>
<style scoped>
.devices {
  margin: 16px 0;
  overflow-wrap: anywhere;
}
summary {
  font-weight: 600;
  cursor: pointer;
}
header,
.actions {
  flex-wrap: wrap;
}
</style>
