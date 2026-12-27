<script setup lang="ts">
import { ref } from "vue";
import { api, db, busy, guard } from "../data";
import type { Body } from "../types/ledger";
const category = ref<Body<"feedback">["Category"]>("使用问题"),
  body = ref("");
function send() {
  guard(async () => {
    await api("feedback", { Category: category.value, Body: body.value });
    body.value = "";
  });
}
</script>
<template>
  <article>
    <details>
      <summary>平台反馈与工单</summary>
      <form @submit.prevent="send">
        <label
          >反馈类别<select v-model="category">
            <option>使用问题</option>
            <option>功能建议</option>
            <option>故障反馈</option>
          </select></label
        >
        <label
          >反馈内容<textarea
            v-model.trim="body"
            maxlength="1000"
            required
            placeholder="请勿填写密码、租客身份或账务信息"
          ></textarea>
        </label>
        <button :disabled="busy" class="primary">提交反馈</button>
      </form>
      <div v-for="t in db.Tickets" :key="t.ID">
        <h3>{{ t.Category }} · {{ t.Status }}</h3>
        <small>{{ t.Created }}</small>
        <p>{{ t.Body }}</p>
        <p v-if="t.Reply">平台回复　{{ t.Reply }}</p>
      </div>
    </details>
  </article>
</template>
<style scoped>
summary {
  cursor: pointer;
}
p {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
