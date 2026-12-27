<script setup lang="ts">
import Commerce from "./Commerce.vue";
import { computed, ref } from "vue";
import { api, ApiError, guard, busy, yuan } from "../../data";
import {
  Activity,
  Building2,
  Users,
  MessagesSquare,
  Megaphone,
  ScrollText,
  LayoutDashboard,
  LogOut,
  RefreshCw,
} from "lucide-vue-next";
import type { Schema, Body, AdminRoute } from "../../types/ledger";
type Entry = Schema["DirectoryRow"];
type Ticket = Schema["Ticket"];
type Dashboard = Schema["OperatorState"];
type MessageDraft = Schema["NoticeTemplate"];
const audience = ref<NonNullable<Body<"admin/publish">["Audience"]>>("房东");
let draftKey = "",
  fingerprint = "";
function useTemplate(t: MessageDraft) {
  if ((title.value || body.value) && !confirm("替换正在编辑的内容？")) return;
  title.value = t.Title;
  body.value = t.Body;
  if (t.Audience === "全部" || t.Audience === "房东" || t.Audience === "租客")
    audience.value = t.Audience;
}
function removeTemplate(ID: string) {
  if (confirm("删除模板？已经发布的公告会保留。"))
    request("remove-template", { ID });
}
function publish() {
  const draft = {
    Title: title.value,
    Body: body.value,
    Audience: audience.value,
  };
  const hash = JSON.stringify(draft);
  if (
    !confirm(
      "确认发布给" +
        (audience.value === "全部"
          ? "全部房东和租客"
          : "全部" + audience.value) +
        "？",
    )
  )
    return;
  if (hash !== fingerprint) {
    draftKey = crypto.randomUUID();
    fingerprint = hash;
  }
  request("publish", { ...draft, Key: draftKey });
}
const menu = [
  ["工作台", LayoutDashboard],
  ["成员账号", Users],
  ["组织", Building2],
  ["会员与交易", ScrollText],
  ["反馈工单", MessagesSquare],
  ["公告", Megaphone],
  ["系统监控", Activity],
  ["操作审计", ScrollText],
] as const;
const data = ref<Dashboard>(),
  page = ref("工作台"),
  name = ref(""),
  password = ref(""),
  code = ref(""),
  search = ref(""),
  title = ref(""),
  body = ref(""),
  ready = ref(false);
const admin = computed(() =>
  data.value?.Role === "管理员" ? data.value : undefined,
);
const health = computed(() => admin.value?.Health);
const billing = computed(() => health.value?.LatestBilling);
const growth = computed(() => admin.value?.Growth);
function percent(count: number, total: number) {
  return total ? ((100 * count) / total).toFixed(1) + "%" : "暂无样本";
}
const replies = ref<Record<string, string>>({});
function request<P extends AdminRoute>(path: P, params: Body<`admin/${P}`>) {
  return guard(async () => {
    try {
      if (path === "logout") {
        await api("admin/logout", {}, "single");
        data.value = undefined;
      } else {
        const endpoint: Exclude<AdminRoute, "logout"> = path;
        data.value = await api<`admin/${Exclude<AdminRoute, "logout">}`>(
          `admin/${endpoint}`,
          {
            NoticePage: path === "publish" ? 1 : admin.value?.NoticePage,
            ...params,
            Search: search.value,
          },
          "single",
        );
      }
      if (path === "login") password.value = "";
      if (path === "logout") {
        password.value = search.value = body.value = title.value = "";
        replies.value = {};
        page.value = "工作台";
      }
      if (data.value?.Role === "客服") page.value = "反馈工单";
      if (path === "publish" || path === "logout") {
        body.value = title.value = fingerprint = draftKey = "";
        audience.value = "房东";
      }
    } catch (e) {
      if (e instanceof ApiError && e.status === 401 && path !== "login") {
        data.value = undefined;
        return;
      }
      throw e;
    } finally {
      if (path === "login") code.value = "";
      ready.value = true;
    }
  });
}
function toggle(x: Entry) {
  if (
    confirm(
      (x.Enabled ? "停用后会立即注销相关房东会话。确定停用" : "确定启用") +
        x.Name +
        "？",
    )
  )
    request(page.value === "组织" ? "organization" : "user", {
      ID: x.ID,
      Enabled: !x.Enabled,
    });
}
function answer(t: Ticket, Status: "处理中" | "已解决") {
  request("reply", {
    ID: t.ID,
    Revision: t.Revision,
    Reply: replies.value[t.ID],
    Status,
  });
}
request("state", {});
</script>
<template>
  <div class="center" v-if="!ready">正在连接运营后台…</div>
  <div class="center" v-else-if="!data">
    <form
      class="login"
      @submit.prevent="
        request('login', { Name: name, Password: password, Code: code })
      "
    >
      <img src="/mark.svg" width="48" />
      <h1>租易居 · 运营后台</h1>
      <label
        >运营账号<input v-model.trim="name" required autocomplete="username"
      /></label>
      <label
        >密码<input
          type="password"
          v-model="password"
          required
          autocomplete="current-password"
      /></label>
      <label
        >动态码<input
          v-model.trim="code"
          inputmode="numeric"
          autocomplete="one-time-code"
          maxlength="6"
          pattern="[0-9]{6}"
          placeholder="6 位数字，未启用的演示账号可留空"
      /></label>
      <button class="primary" :disabled="busy">登录</button>
    </form>
  </div>
  <div class="ops" v-else>
    <div class="rail">
      <div class="brand"><img src="/mark.svg" width="32" />运营后台</div>
      <template v-for="[label, icon] in menu"
        ><button
          v-if="data.Role === '管理员' || label === '反馈工单'"
          :class="{ on: page === label }"
          @click="page = label"
        >
          <component :is="icon" />{{ label }}
        </button></template
      >
      <button @click="request('logout', {})">
        <LogOut />退出 {{ data.Name }}
      </button>
    </div>
    <div class="content">
      <header>
        <h1>{{ page }}</h1>
        <button @click="request('state', {})" :disabled="busy">
          <RefreshCw />刷新
        </button>
      </header>
      <template v-if="data.Role === '管理员' && page === '工作台'">
        <div class="numbers">
          <article v-for="(v, k) in data.Counts">
            <small>{{ k }}</small><strong>{{ v }}</strong>
          </article>
        </div>
        <p>活跃组织按近七天有人工操作记录的组织去重统计。</p>
        <template v-if="growth">
          <h2>组织转化与留存</h2>
          <div class="numbers">
            <article>
              <small>首次出账率</small
              ><strong>{{
                percent(growth.Billed, growth.Organizations)
              }}</strong
              ><small
                >{{ growth.Billed }} / {{ growth.Organizations }} 个组织</small
              >
            </article>
            <article>
              <small>模拟付费转化率</small
              ><strong>{{ percent(growth.Paid, growth.Organizations) }}</strong
              ><small>{{ growth.Paid }} 个组织有未退款支付</small>
            </article>
            <article>
              <small>七日留存率</small
              ><strong>{{ percent(growth.Retained, growth.Previous) }}</strong
              ><small
                >上期活跃 {{ growth.Previous }} 个，本期回访
                {{ growth.Retained }} 个</small
              >
            </article>
          </div>
          <p>
            出账与付费按现存组织去重。留存比较最近两个连续七天，排除自动出账。试用和已退款订单不计付费。
          </p>
          <h2>模拟订阅流水 · 近 30 天</h2>
          <div class="numbers">
            <article>
              <small>模拟支付</small
              ><strong>{{ yuan(growth.Payments30) }}</strong>
            </article>
            <article>
              <small>模拟退款</small
              ><strong>{{ yuan(growth.Refunds30) }}</strong>
            </article>
            <article>
              <small>模拟净收款</small
              ><strong>{{ yuan(growth.Payments30 - growth.Refunds30) }}</strong>
            </article>
          </div>
          <p>按交易发生时间统计，仅供演示，不含房东租金和押金。</p>
        </template>
        <h2>组织注册来源</h2>
        <article v-for="c in data.Channels">
          <header>
            <b>{{ c.Channel }}</b><small
              >{{ c.Registrations }} 个组织 · {{ c.Billed }} 个已出账 ·
              {{ c.Paid }} 个模拟付费</small
            >
          </header>
        </article>
        <h2>待跟进</h2>
        <button
          class="row"
          v-for="t in data.Tickets?.filter((t) => t.Status !== '已解决').slice(
            0,
            5,
          )"
          @click="page = '反馈工单'"
        >
          {{ t.Category }} · {{ t.Created }} <b>{{ t.Status }}</b>
        </button>
        <p v-if="!data.Counts.未结工单">暂无未结工单</p>
      </template>
      <template
        v-if="
          data.Role === '管理员' && (page === '成员账号' || page === '组织')
        "
      >
        <form class="find" @submit.prevent="request('state', {})">
          <input
            v-model.trim="search"
            placeholder="输入名称或完整编号"
          /><button class="primary">查询</button>
        </form>
        <small>显示最近 100 条匹配记录</small>
        <article
          v-for="x in page === '组织' ? data.Organizations : data.Users"
          :key="x.ID"
        >
          <header>
            <b>{{ x.Name }}</b><button :disabled="busy" @click="toggle(x)">
              {{ x.Enabled ? "停用" : "启用" }}
            </button>
          </header>
          <small>{{ x.Created }} · {{ x.ID }}</small>
        </article></template
      >
      <Commerce
        v-if="data.Role === '管理员' && page === '会员与交易'"
        :info="data.Commerce"
        :request="request"
        @expired="data = undefined"
      />
      <template v-if="page === '反馈工单'">
        <p v-if="!data.Tickets?.length">暂无工单</p>
        <article v-for="t in data.Tickets" :key="t.ID">
          <header>
            <b>{{ t.Category }} · {{ t.Status }}</b
            ><small>{{ t.Created }}</small>
          </header>
          <p>{{ t.Body }}</p>
          <p v-if="t.Reply">最近回复　{{ t.Reply }}</p>
          <template v-if="t.Status !== '已解决'">
            <textarea
              v-model="replies[t.ID]"
              maxlength="1000"
              placeholder="回复提交人"
            ></textarea>
            <div class="actions">
              <button
                v-for="s in ['处理中', '已解决'] as const"
                :disabled="busy || !replies[t.ID]?.trim()"
                @click="answer(t, s)"
              >
                {{ s }}
              </button>
            </div></template
          >
        </article></template
      >
      <template v-if="data.Role === '管理员' && page === '公告'">
        <article>
          <h3>站内通知</h3>
          <details v-if="data.Templates?.length">
            <summary>消息模板 · {{ data.Templates.length }}</summary>
            <header v-for="t in data.Templates" :key="t.ID">
              <button @click="useTemplate(t)">
                {{ t.Title }} · {{ t.Audience }}
              </button>
              <button :disabled="busy" @click="removeTemplate(t.ID)">
                删除模板
              </button>
            </header>
          </details>
          <form @submit.prevent="publish">
            <label
              >接收范围<select v-model="audience">
                <option>房东</option>
                <option>租客</option>
                <option value="全部">房东和租客</option>
              </select></label
            >
            <small
              >所选范围内的所有账号均可查看，请勿填写个人资料和账务明细。</small
            >
            <label
              >公告标题<input v-model.trim="title" required maxlength="80"
            /></label>
            <label
              >公告正文<textarea
                v-model.trim="body"
                required
                maxlength="1000"
              ></textarea>
            </label>
            <div class="actions">
              <button
                type="button"
                :disabled="busy || !title || !body"
                @click="
                  request('template', {
                    Title: title,
                    Body: body,
                    Audience: audience,
                  })
                "
              >
                保存为模板
              </button>
              <button class="primary" :disabled="busy">发布公告</button>
            </div>
          </form>
        </article>
        <h3>发布记录 · 共 {{ data.NoticeTotal }} 条</h3>
        <div v-if="data.NoticeTotal > 50" class="actions">
          <button
            :disabled="busy || data.NoticePage <= 1"
            @click="request('state', { NoticePage: data.NoticePage - 1 })"
          >
            上一页
          </button>
          <small>第 {{ data.NoticePage }} 页</small>
          <button
            :disabled="busy || data.NoticePage * 50 >= data.NoticeTotal"
            @click="request('state', { NoticePage: data.NoticePage + 1 })"
          >
            下一页
          </button>
        </div>
        <article v-for="n in data.Notices" :key="n.ID">
          <header>
            <b>{{ n.Title }}</b><button
              v-if="n.Published"
              @click="request('withdraw', { ID: n.ID })"
            >
              撤回</button
            ><small v-else>已撤回</small>
          </header>
          <small
            >{{ n.Created }} · {{ n.Author || "历史公告" }} · {{ n.Audience }} ·
            {{ n.Readers || 0 }} 个账号确认已读</small
          >
          <p style="white-space: pre-wrap">{{ n.Body }}</p>
        </article>
      </template>
      <template v-if="data.Role === '管理员' && page === '系统监控' && health">
        <article>
          <h3>自动出账</h3>
          <p v-if="!billing?.StartedAt">等待首次扫描</p>
          <p v-else-if="!billing.FinishedAt">
            正在扫描，开始于 {{ new Date(billing.StartedAt * 1000).toLocaleString() }}
          </p>
          <template v-else>
            <strong v-if="billing.ScanFailed" role="alert">
              扫描中断，可能有组织未检查。请核对数据库连接和服务日志。
            </strong>
            <strong v-else-if="billing.Failed" role="alert">
              部分组织出账失败，请核查服务日志。下次扫描会重新检查未出账的账期。
            </strong>
            <p v-else>本轮全部成功</p>
            <p>
              {{ new Date(billing.FinishedAt * 1000).toLocaleString() }} ·
              已检查 {{ billing.Scanned }} 个组织 · 失败 {{ billing.Failed }} 个 ·
              新增 {{ billing.Issued }} 张账单
            </p>
          </template>
          <small>最近一次全部成功　{{
            health.Billing
              ? new Date(health.Billing * 1000).toLocaleString()
              : "暂无记录"
          }}</small>
        </article>
        <article>
          <h3>登录异常记录</h3>
          <p>
            当前实例近 15 分钟的失败或限流请求，最多展示 100 条。重启后清空。
          </p>
          <strong
            v-if="
              (data.LoginAlerts?.length ?? 0) >= 5 ||
              data.LoginAlerts?.some((x) => x.Status === 429)
            "
            >失败较多或触发限流，请结合请求编号核查日志。</strong
          >
          <details v-if="data.LoginAlerts?.length">
            <summary>查看 {{ data.LoginAlerts?.length }} 条记录</summary>
            <p
              v-for="x in data.LoginAlerts"
              :key="x.RequestID"
              style="overflow-wrap: anywhere"
            >
              {{ new Date(x.At * 1000).toLocaleTimeString() }} ·
              {{ x.Portal }} · {{ x.Status === 429 ? "限流" : "失败" }} ·
              {{ x.RequestID }}
            </p>
          </details>
          <small v-else>暂无异常记录</small>
        </article>
        <article>
          <h3>接口响应时间</h3>
          <p>
            近 15 分钟每组最多 512 次请求。95% 的服务端处理在所示时间内完成。
          </p>
          <p v-if="!data.Latency?.length">暂无样本</p>
          <p v-for="row in data.Latency" :key="row.Group">
            {{ row.Group }} · P95 {{ row.P95ms.toFixed(1) }} ms ·
            {{ row.Samples }} 次 · {{ row.Errors }} 次服务端错误
          </p>
        </article>
        <p>自本次服务启动以来</p>
        <div class="numbers">
          <article
            v-for="[k, v] in [
              ['接口请求', health.Requests],
              ['服务端错误', health.Errors],
              ['平均耗时', health.MeanMs.toFixed(1) + ' ms'],
              ['等待数据库连接', data.Pool.Waits + ' 次'],
              ['累计等待时间', data.Pool.WaitMs + ' ms'],
              ['空闲连接', data.Pool.Idle],
              ['超出空闲上限关闭', data.Pool.Closed],
              [
                '数据库使用中 / 已连接 / 上限',
                [health.InUse, health.Open, health.Max].join(' / '),
              ],
              ['Go 堆内存', (health.Heap / 1048576).toFixed(1) + ' MB'],
              ['累计出账错误', health.Failures],
            ]"
          >
            <small>{{ k }}</small><strong>{{ v }}</strong>
          </article>
        </div>
      </template>
      <template v-if="data.Role === '管理员' && page === '操作审计'">
        <article v-for="e in data.Events">
          <header>
            <b>{{ e.Actor }} · {{ e.Operation }}</b
            ><small>{{ e.Created }}</small>
          </header>
          <small>{{ e.Target }}</small>
        </article></template
      >
    </div>
  </div>
</template>
<style scoped>
.ops {
  max-width: 1320px;
  margin: auto;
  display: grid;
  grid-template-columns: 210px 1fr;
  gap: 44px;
  padding: 32px;
}
.rail {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.rail button {
  justify-content: flex-start;
  padding: 13px;
}
.brand {
  margin-bottom: 20px;
}
.content {
  min-width: 0;
  overflow-wrap: anywhere;
}
.numbers {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(195px, 1fr));
  gap: 12px;
}
.numbers article {
  margin: 0;
}
.numbers strong {
  display: block;
  font-size: 25px;
  margin-top: 8px;
}
.find {
  display: flex;
  gap: 10px;
  margin-bottom: 10px;
}
article p {
  white-space: pre-wrap;
}
@media (max-width: 760px) {
  .ops {
    display: block;
    padding: 16px;
  }
  .rail {
    flex-direction: row;
    overflow: auto;
  }
  .brand {
    display: none;
  }
}
</style>
