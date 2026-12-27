<script setup lang="ts">
import { ref, computed } from "vue";
import { api, guard, busy, db, admin } from "../data";
const props = defineProps<{ resident?: boolean }>();
const mode = ref(""),
  current = ref(""),
  confirm = ref(""),
  target = ref("");
const candidates = computed(() =>
  db.value.Members?.filter((m) => !m.Pending && m.Role !== "管理员"),
);
function change(next: string) {
  mode.value = next;
  current.value = confirm.value = target.value = "";
}
function submit() {
  guard(async () => {
    if (confirm.value !== mode.value) throw Error("请输入完整的确认文字");
    if (mode.value === "转交管理员") {
      await api(
        "transfer",
        { Current: current.value, Name: target.value, Confirm: "转交管理员" },
        "single",
      );
    } else if (mode.value === "注销账号") {
      await api(
        props.resident ? "resident/close" : "close",
        { Current: current.value, Confirm: "注销账号" },
        "single",
      );
    } else throw Error("请先选择操作");
    location.reload();
  });
}
</script>
<template>
  <article class="exit">
    <div v-if="!mode" class="actions">
      <button v-if="!resident && admin" @click="change('转交管理员')">
        转交管理员
      </button>
      <button @click="change('注销账号')">注销账号</button>
    </div>
    <form v-else @submit.prevent="submit">
      <h3>{{ mode }}</h3>
      <template v-if="mode === '转交管理员'">
        <p>
          仅转交当前组织。接收人将获得全部管理权限，你将变为经办。双方需重新登录。
        </p>
        <label
          >接收成员<select v-model="target" required>
            <option value="">请选择已激活成员</option>
            <option v-for="m in candidates" :key="m.Name" :value="m.Name">
              {{ m.Name }}
            </option>
          </select></label
        >
      </template>
      <template v-else>
        <p>
          此操作不可撤销，将清除登录凭据、恢复码和全部会话。合同、账单、凭证及审计历史会保留。
        </p>
        <p v-if="resident">
          全部租约将解除绑定。注销不代表退租，仍需与房东办理交接。
        </p>
        <p v-else>
          你将退出所有组织。请先转交有其他成员、房源或订单的组织。仅你一人的无房源、无订单组织将一并停用。
        </p>
      </template>
      <label
        >验证当前密码<input
          type="password"
          required
          autocomplete="current-password"
          v-model="current"
      /></label>
      <label
        >请输入「{{ mode }}」<input
          required
          v-model="confirm"
          autocomplete="off"
      /></label>
      <div class="actions">
        <button type="button" :disabled="busy" @click="change('')">取消</button>
        <button class="primary" :disabled="busy || confirm !== mode">
          确认{{ mode }}
        </button>
      </div>
    </form>
  </article>
</template>
<style scoped>
.exit form {
  display: grid;
  gap: 14px;
}
.exit p {
  line-height: 1.65;
}
</style>
