<script setup lang="ts">
import { computed } from "vue";
import { api, busy, guard } from "../data";
import type { Schema } from "../types/ledger";
type Notice = Schema["Notice"];
const props = defineProps<{ items?: Notice[] | null; resident?: boolean }>();
const emit = defineEmits<{ update: [items: Notice[]] }>();
const unread = computed(() => props.items?.filter((n) => !n.Read).length || 0);
function read(ID: string) {
  guard(async () => {
    const result = await api(
      props.resident ? "resident/notice-read" : "notice-read",
      { ID },
      "single",
    );
    emit("update", result.Notices || []);
  });
}
</script>
<template>
  <article v-if="items?.length" class="inbox">
    <details>
      <summary>
        站内通知 <small>{{ unread ? unread + " 条未读" : "全部已读" }}</small>
      </summary>
      <details v-for="n in items" :key="n.ID">
        <summary>
          {{ n.Title }} <small>{{ n.Read ? "已读" : "未读" }}</small>
        </summary>
        <small>{{ n.Created }} · 平台公告</small>
        <p>{{ n.Body }}</p>
        <button v-if="!n.Read" :disabled="busy" @click="read(n.ID)">
          确认已读
        </button>
      </details>
    </details>
  </article>
</template>
<style scoped>
.inbox {
  overflow-wrap: anywhere;
}
summary {
  cursor: pointer;
  padding: 8px 0;
  font-weight: 600;
}
details details {
  margin: 8px 0;
}
p {
  white-space: pre-wrap;
  line-height: 1.6;
}
small {
  font-weight: 400;
  margin-left: 6px;
}
</style>
