<script setup lang="ts">
import Feedback from "../../components/Feedback.vue";
import Recovery from "../../components/Recovery.vue";
import AccountExit from "../../components/AccountExit.vue";
import Subscription from "../../components/Subscription.vue";
import { Plus } from "lucide-vue-next";
import { ref } from "vue";
import {
  db as d,
  admin,
  api,
  guard,
  busy,
  saveFile,
  platform,
} from "../../data";
function switchOrganization(OrganizationID: string) {
  guard(async () => {
    await api("switch", { OrganizationID }, "single");
    location.reload();
  });
}
const current = ref(""),
  password = ref(""),
  confirm = ref(""),
  query = ref("");
function changePassword() {
  guard(async () => {
    if (password.value !== confirm.value) throw Error("两次输入的新密码不一致");
    await api(
      "password",
      { Current: current.value, Password: password.value },
      "single",
    );
    location.reload();
  });
}
function resetMember(Name: string) {
  ask("立即注销该成员的全部会话并生成新激活码？", async () => {
    const result = await api("reset", { Name });
    window.prompt(
      "请私下交给该成员，30 分钟内通过激活入口设置密码",
      result.Invite,
    );
    d.value.Invite = "";
  });
}
import { theme, open, ask } from "../../stores/workspace";
</script>
<template>
  <Feedback v-if="platform" />
  <Subscription v-if="platform && admin" />
  <article v-if="platform"><Recovery issue /></article>
  <article v-if="platform">
    <h3>我的组织</h3>
    <header v-for="o in d.Organizations" :key="o.ID">
      <span>{{ o.Name }} · {{ o.Role }}</span>
      <small v-if="d.OrganizationID === o.ID">当前组织</small>
      <button v-else :disabled="busy" @click="switchOrganization(o.ID)">
        切换组织
      </button>
    </header>
  </article>
  <article>
    <header>
      界面外观<select v-model="theme">
        <option>自动</option>
        <option>浅色</option>
        <option>深色</option>
      </select>
    </header>
  </article>
  <article>
    <details>
      <summary>修改我的密码</summary>
      <form @submit.prevent="changePassword">
        <label
          >原密码<input
            type="password"
            autocomplete="current-password"
            required
            v-model="current"
        /></label>
        <label
          >新密码（至少 10 字节）<input
            type="password"
            autocomplete="new-password"
            required
            v-model="password"
        /></label>
        <label
          >再次输入新密码<input
            type="password"
            autocomplete="new-password"
            required
            v-model="confirm"
        /></label>
        <button class="primary" :disabled="busy">保存并退出所有设备</button>
      </form>
    </details>
  </article>
  <template v-if="admin"
    ><div class="actions">
      <button class="primary" @click="open('设置')">合同模板与提醒</button
      ><button @click="open('邀请')"><Plus />邀请成员</button>
    </div>
    <h3>{{ platform ? "组织成员" : "家庭成员" }}</h3>
    <article v-for="u in d.Members">
      <header>
        {{ u.Name }} · {{ u.Role }} {{ u.Pending ? "待激活" : ""
        }}<button
          v-if="u.Name !== d.Me?.Name"
          @click="
            ask('更改权限后该成员需要重新登录，确定吗？', () =>
              api('role', {
                Name: u.Name,
                Role: u.Role === '经办' ? '只读' : '经办',
              }),
            )
          "
        >
          改为{{ u.Role === "经办" ? "只读" : "经办" }}</button
        ><button
          v-if="u.Name !== d.Me?.Name"
          @click="
            ask('移除后将立即退出登录，确定吗？', () =>
              api('remove', { Name: u.Name }),
            )
          "
        >
          移除
        </button>
        <button
          v-if="!platform && u.Role !== '管理员'"
          @click="resetMember(u.Name)"
        >
          重置密码
        </button>
      </header>
    </article>
    <details>
      <summary>附件管理 · {{ d.Files.length }} 个</summary>
      <input v-model="query" placeholder="按文件名查找" />
      <button
        class="row"
        v-for="f in d.Files.filter((f) =>
          f.Name.toLowerCase().includes(query.toLowerCase()),
        )"
        :key="f.ID"
        @click="
          guard(async () =>
            saveFile(await api(`download?id=${f.ID}`, {}, 'blob'), f.Name),
          )
        "
      >
        {{ f.Name }}
      </button>
    </details>
    <h3>最近操作</h3>
    <article v-for="a in d.Logs">
      <small>{{ a.Time }}</small>　{{ a.Actor }} · {{ a.Operation }}
      <small>{{ a.Target }}</small>
    </article></template
  >
  <AccountExit v-if="platform" />
</template>
