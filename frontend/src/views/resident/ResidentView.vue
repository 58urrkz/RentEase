<script setup lang="ts">
import { ref } from "vue";
import Recovery from "../../components/Recovery.vue";
import AccountExit from "../../components/AccountExit.vue";
import NoticeInbox from "../../components/NoticeInbox.vue";
import { api, ApiError, guard, busy, fen, yuan } from "../../data";
import { ElMessage } from "element-plus";
import type { Schema, Body } from "../../types/ledger";
const data = ref<Schema["ResidentState"]>(),
  account = ref(""),
  password = ref(""),
  code = ref(location.hash.slice(1));
const note = ref(""),
  kind = ref<Body<"resident/submit">["Kind"]>("报修"),
  amount = ref(""),
  bill = ref(""),
  file = ref<File>();
if (location.hash) history.replaceState(null, "", location.pathname);
function clear() {
  note.value = "";
  amount.value = "";
  bill.value = "";
  file.value = undefined;
  kind.value = "报修";
}
async function load(
  ...args:
    | ["login", Body<"resident/login">]
    | ["state", Body<"resident/state">?]
    | ["submit", Body<"resident/submit">]
    | ["logout"]
) {
  const [op, params] = args;
  try {
    if (op === "logout") {
      await api("resident/logout", {}, "single");
      data.value = undefined;
    } else {
      data.value =
        op === "login"
          ? await api("resident/login", params, "single")
          : op === "submit"
            ? await api("resident/submit", params, "single")
            : await api("resident/state", params ?? {}, "single");
    }
  } catch (e) {
    // A removed link can coexist with other valid leases. Discard the old
    // snapshot before requesting the server-selected lease. Never replay a write.
    if (
      op === "state" &&
      params?.Lease &&
      e instanceof ApiError &&
      e.status === 422
    ) {
      data.value = undefined;
      clear();
      await load("state");
      ElMessage.warning("租约授权已变化，已刷新可查看的租约");
      return;
    }
    if (e instanceof ApiError && e.status === 401) {
      data.value = undefined;
      clear();
      if (op === "state" && !params) return;
    }
    throw e;
  }
  clear();
  if (op === "login") {
    password.value = "";
    code.value = "";
  }
}
if (!code.value) guard(() => load("state"));
function refresh(index?: number) {
  const current = data.value;
  if (!current || !("Current" in current)) return;
  const link = index === undefined ? current.Current : current.Links[index];
  if (link) {
    const { Org, Lease, Tenant } = link;
    guard(() => load("state", { Org, Lease, Tenant }));
  }
}
function login() {
  guard(() =>
    load("login", {
      Name: account.value,
      Password: password.value,
      Code: code.value,
    }),
  );
}
function pay(b: Schema["ResidentBill"]) {
  kind.value = "缴费";
  bill.value = b.ID;
  amount.value = String(b.Due / 100);
  document.getElementById("submit")?.scrollIntoView();
}
function submit() {
  guard(async () => {
    if (!data.value || !("Current" in data.value)) throw Error("请选择租约");
    const { Org, Lease, Tenant } = data.value.Current;
    const base = {
      Org,
      Lease,
      Tenant,
      Note: note.value,
      Key: crypto.randomUUID(),
    };
    const Kind = kind.value;
    if (Kind === "缴费") {
      const f = file.value;
      if (!f || f.size > 4194304) throw Error("请选择 4 MB 以内的缴费凭证");
      const Bill = bill.value,
        Amount = fen(amount.value);
      const Proof = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result).split(",")[1]);
        reader.onerror = () => reject(Error("读取凭证失败"));
        reader.readAsDataURL(f);
      });
      await load("submit", { ...base, Kind, Bill, Amount, Proof });
    } else await load("submit", { ...base, Kind });
    ElMessage.success("已发送给房东");
  });
}
</script>
<template>
  <div v-if="!data" class="center">
    <div class="login">
      <form style="display: grid; gap: 14px" @submit.prevent="login">
        <img src="/mark.svg" width="48" />
        <h1>租易居 · 租客</h1>
        <p>
          {{
            code
              ? "首次绑定请设置账号和密码，已有租客账号请用原密码。"
              : "首次使用请向房东索取租约邀请。"
          }}
        </p>
        <label
          >租客账号<input
            required
            autocomplete="username"
            v-model.trim="account"
        /></label>
        <label
          >密码<input
            required
            type="password"
            autocomplete="current-password"
            v-model="password"
            placeholder="至少 10 字节"
        /></label>
        <label
          >租约邀请码<input v-model.trim="code" placeholder="已绑定可留空"
        /></label>
        <button class="primary" :disabled="busy">
          {{ code ? "绑定租约" : "登录" }}
        </button>
      </form>
      <Recovery resident />
    </div>
  </div>
  <div v-else class="resident">
    <header>
      <h1>我的租约</h1>
      <button @click="guard(() => load('logout'))">退出</button>
    </header>
    <NoticeInbox
      resident
      :items="data.Notices"
      @update="data.Notices = $event"
    />
    <article><Recovery issue resident /></article>
    <AccountExit resident />
    <template v-if="!('Current' in data)">
      <p>暂无授权租约，请联系房东重新邀请。</p>
      <button :disabled="busy" @click="guard(() => load('state'))">
        刷新租约
      </button>
    </template>
    <template v-else>
      <select
        aria-label="选择租约"
        :disabled="busy"
        @change="refresh(Number(($event.target as HTMLSelectElement).value))"
      >
        <option
          v-for="(l, i) in data.Links"
          :value="i"
          :selected="
            l.Lease === data.Current.Lease &&
            l.Tenant === data.Current.Tenant &&
            l.Org === data.Current.Org
          "
        >
          {{ l.Label }}
        </option>
      </select>
      <article>
        <header>
          <b>{{ data.Closed ? "已退租" : "租期" }}</b><span
            >{{ data.Start }} 至 {{ data.Closed || data.End }}</span
          >
        </header>
        <p>合同押金 {{ yuan(data.Deposit) }}</p>
        <details>
          <summary>合同条款</summary>
          <div v-for="v in data.Versions">
            <p>{{ v.From }} 起 · 月租 {{ yuan(v.Rent) }}</p>
            <p>{{ v.Template || "暂无补充条款" }}</p>
          </div>
        </details>
      </article>
      <h2>费用账单</h2>
      <article v-for="b in data.Bills" :key="b.ID">
        <header>
          <b>{{ b.Kind }}</b><small>{{ b.Date }}</small>
        </header>
        <p v-for="line in b.Lines">{{ line.Name }}　{{ yuan(line.Amount) }}</p>
        <header>
          <b>{{
            b.Due > 0
              ? "待缴 " + yuan(b.Due)
              : b.Due < 0
                ? "待退 " + yuan(-b.Due)
                : "已结清"
          }}</b>
          <button
            v-if="!data.Closed && b.Due > 0"
            class="primary"
            @click="pay(b)"
          >
            提交凭证
          </button>
        </header>
      </article>
      <article>
        <details>
          <summary>水电读数</summary>
          <p v-for="m in data.Meters">
            {{ m.Date }} · 水 {{ m.Water / 1000 }} 吨 · 电
            {{ m.Power / 1000 }} 度
          </p>
        </details>
      </article>
      <article id="submit" v-if="!data.Closed">
        <h2>联系房东</h2>
        <form @submit.prevent="submit">
          <select v-model="kind" aria-label="申请类型">
            <option v-if="bill">缴费</option>
            <option>报修</option>
            <option>续租</option>
            <option>退租</option>
          </select>
          <template v-if="kind === '缴费'">
            <label
              >实付金额（元）<input
                inputmode="decimal"
                v-model="amount"
                required
            /></label>
            <label
              >付款凭证<input
                type="file"
                accept="image/png,image/jpeg,application/pdf"
                required
                @change="file = ($event.target as HTMLInputElement).files?.[0]"
            /></label>
            <small>请先向房东付款，凭证经房东核实后入账。</small></template
          >
          <label
            >说明<textarea
              v-model="note"
              maxlength="512"
              :required="kind !== '缴费'"
            ></textarea>
          </label>
          <button class="primary" :disabled="busy">发送申请</button>
        </form>
      </article>
      <header>
        <h2>申请记录</h2>
        <button @click="refresh()">刷新</button>
      </header>
      <article v-for="r in data.Requests">
        <header>
          <b>{{ r.Kind }} {{ r.Amount ? yuan(r.Amount) : "" }}</b
          ><span>{{ r.Status }}</span>
        </header>
        <p>{{ r.Note }}</p>
        <p v-if="r.Reply">房东回复　{{ r.Reply }}</p>
        <small>{{ r.Created }}</small>
      </article>
    </template>
  </div>
</template>
<style scoped>
.resident {
  max-width: 640px;
  margin: auto;
  padding: 24px 18px 80px;
  overflow-wrap: anywhere;
}
.resident p {
  white-space: pre-wrap;
}
.resident h2 {
  font-size: 19px;
}
.resident header {
  flex-wrap: wrap;
  gap: 10px;
}
.resident summary {
  cursor: pointer;
}
.resident article {
  margin: 14px 0;
}
</style>
