<script setup lang="ts">
import { ref } from "vue";
import { api, busy, guard } from "../data";
import { ElMessage } from "element-plus";
const props = defineProps<{ resident?: boolean; issue?: boolean }>();
const opened = ref(false),
  name = ref(""),
  password = ref(""),
  repeat = ref(""),
  code = ref("");
function close() {
  opened.value = false;
  password.value = repeat.value = code.value = name.value = "";
}
function submit() {
  guard(async () => {
    if (props.issue) {
      const result = await api(
        props.resident ? "resident/recovery-code" : "recovery-code",
        { Current: password.value },
        "single",
      );
      password.value = "";
      code.value = result.Recovery;
      return;
    }
    if (password.value !== repeat.value) throw Error("两次输入的新密码不一致");
    await api(
      props.resident ? "resident/recover" : "recover",
      { Name: name.value, Recovery: code.value, Password: password.value },
      "single",
    );
    close();
    ElMessage.success("密码已重置，请重新登录并生成新的恢复码");
  });
}
</script>
<template>
  <section class="recovery">
    <button v-if="!opened" type="button" @click="opened = true">
      {{ issue ? "管理密码恢复码" : "忘记密码" }}
    </button>
    <template v-else>
      <h3>{{ issue ? "一次性恢复码" : "找回密码" }}</h3>
      <template v-if="issue && code">
        <p>仅显示这一次，请保存到密码管理器，勿转发给他人。</p>
        <output>{{ code }}</output>
        <button @click="close">已保存并隐藏</button>
      </template>
      <form v-else @submit.prevent="submit">
        <template v-if="issue">
          <p>恢复码有效期 90 天，只能使用一次。重新生成会立即替换旧码。</p>
          <label
            >当前密码<input
              type="password"
              autocomplete="current-password"
              v-model="password"
              required
          /></label>
        </template>
        <template v-else>
          <p>
            请输入之前为{{
              resident ? "租客" : "房东"
            }}账号保存的恢复码。重置后所有设备需要重新登录。
          </p>
          <label
            >找回账号<input
              autocomplete="username"
              v-model.trim="name"
              required
          /></label>
          <label
            >一次性恢复码<input
              type="password"
              autocomplete="off"
              v-model.trim="code"
              required
          /></label>
          <label
            >新密码<input
              type="password"
              autocomplete="new-password"
              v-model="password"
              required
              placeholder="至少 10 字节"
          /></label>
          <label
            >确认新密码<input
              type="password"
              autocomplete="new-password"
              v-model="repeat"
              required
          /></label>
        </template>
        <button class="primary" :disabled="busy">
          {{ issue ? "生成新恢复码" : "重置密码" }}
        </button>
        <button type="button" :disabled="busy" @click="close">取消</button>
      </form>
    </template>
  </section>
</template>
<style scoped>
.recovery {
  width: 100%;
  min-width: 0;
}
form {
  display: grid;
  gap: 12px;
}
output {
  display: block;
  overflow-wrap: anywhere;
  user-select: all;
  font-family: monospace;
  margin: 16px 0;
}
p {
  font-size: 14px;
  line-height: 1.6;
}
</style>
