<script setup lang="ts">
import { ref } from "vue";
import {
  ArrowRight,
  Building2,
  ReceiptText,
  KeyRound,
  CheckCircle2,
} from "lucide-vue-next";
import type { Result } from "../../types/ledger";
import { publicApi, yuan, qty, fen, guard, busy } from "../../data";
const path = location.pathname;
const channel = new URLSearchParams(location.search).get("ref") || "";
const link = (p: string) =>
  p +
  (channel
    ? (p.includes("?") ? "&" : "?") + "ref=" + encodeURIComponent(channel)
    : "");
const signup = link("/landlord?signup=1");
const rent = ref("1800"),
  water = ref("12"),
  power = ref("150");
const result = ref<Result<"trial">>();
function trial(Paid = false) {
  guard(async () => {
    result.value = await publicApi("trial", {
      Rent: fen(rent.value),
      Water: qty(water.value),
      Power: qty(power.value),
      Paid,
    });
  });
}
const faq = [
  [
    "如何生成第一张账单？",
    "房东注册后，在房源页选择添加房源，填写楼栋、楼层和月租。选择一间空房登记入住，填写租期、租金、租客和起始表数。预览并确认保存，首期账单就会出现在账单页。",
  ],
  [
    "如何邀请家人一起管理？",
    "在设置中邀请成员。选择只读或经办权限，将邀请码私下交给本人。对方在房东登录页选择加入组织。",
  ],
  [
    "租客如何查看账单？",
    "房东在租约详情里选择入住人并邀请租客。租客使用专属链接或邀请码绑定租约，邀请 24 小时内有效一次。当前本机演示链接只可在同一台电脑使用。",
  ],
  [
    "水电费如何核对？",
    "进入房源的批量操作，录入累计读数，预览本期用量和新增金额。有换表情况时请先登记换表。",
  ],
  [
    "上传付款凭证后算付清了吗？",
    "租客直接向房东付款。房东核对实际到账后，在租客申请中点击确认到账。平台不代收租金。",
  ],
  [
    "如何联系平台？",
    "登录房东工作台，在设置的「平台反馈与工单」提交问题。请勿附上租客证件、账号密码或付款资料。",
  ],
];
</script>
<template>
  <div class="site">
    <header class="bar">
      <a class="logo" :href="link('/')"
        ><img width="31" src="/mark.svg" />租易居</a
      >
      <div class="links">
        <a :href="link('/help')">帮助中心</a><a href="/tenant">租客入口</a
        ><a class="pill" :href="link('/landlord')">房东登录</a>
      </div>
    </header>
    <template v-if="path === '/'">
      <div class="hero">
        <div>
          <b class="eyebrow">小房东的出租房管理工具</b>
          <h1>每间房的账，<br />一家人都清楚。</h1>
          <p>
            空房、租约、水电和收款，集中在一张房源表里。家人分工管理，租客随时核对自己的账单。
          </p>
          <div class="links">
            <a class="pill" :href="link('/trial')">体验收租 <ArrowRight /></a
            ><a :href="signup">注册房东账号 →</a>
          </div>
        </div>
        <div class="demo">
          <header><b>云栖公寓 · 301</b><small>示例账单</small></header>
          <small>一月应收</small><strong>¥1,956.00</strong>
          <div
            class="line"
            v-for="[name, price] in [
              ['房租', '1,800'],
              ['水费 · 12 吨', '36'],
              ['电费 · 150 度', '120'],
            ]"
          >
            <span>{{ name }}</span><b>¥{{ price }}</b>
          </div>
          <a :href="link('/trial')">试算另一笔账单 <ArrowRight /></a>
        </div>
      </div>
      <div class="features">
        <article
          v-for="[icon, title, copy] in [
            [
              Building2,
              '按楼层看房态',
              '从卡片切换到表格，快速找到空房、待收和临期租约。',
            ],
            [
              ReceiptText,
              '抄表后先核对',
              '批量录入水电表数，逐间预览费用，确认后再出账。',
            ],
            [
              KeyRound,
              '按租约分享',
              '给入住人发专属邀请，租客可查账单、交凭证、报维修。',
            ],
          ] as const"
        >
          <component :is="icon" />
          <h2>{{ title }}</h2>
          <p>{{ copy }}</p>
        </article>
      </div>
      <p class="foot">
        当前为本机体验版，试算无需注册。租客端免费，房东正式套餐待定。请使用虚构资料。
      </p>
    </template>
    <div class="guide" v-else-if="path === '/help'">
      <h1>帮助中心</h1>
      <article v-for="[q, a] in faq">
        <details :open="q === faq[0][0]">
          <summary>{{ q }}</summary>
          <p>{{ a }}</p>
        </details>
      </article>
      <a class="pill" :href="link('/trial')">体验收租</a>
    </div>
    <div class="guide" v-else>
      <b class="eyebrow">云栖公寓 · 301</b>
      <h1>试算一个月的房租</h1>
      <p>
        使用示例房间体验抄表、出账和收款。每次独立计算，数据不会写入房东账本。
      </p>
      <article>
        <form @submit.prevent="trial()" @input="result = undefined">
          <label
            >月租（元）<input v-model="rent" inputmode="decimal" required
          /></label>
          <label
            >用水量（吨） · 每吨 3 元<input
              v-model="water"
              inputmode="decimal"
              required
          /></label>
          <label
            >用电量（度） · 每度 0.8 元<input
              v-model="power"
              inputmode="decimal"
              required
          /></label>
          <button class="primary" :disabled="busy">生成示例账单</button>
        </form>
      </article>
      <article v-if="result">
        <div class="line" v-for="l in result.Lines">
          <span>{{ l.Name }}</span><b>{{ yuan(l.Amount) }}</b>
        </div>
        <h2>应收 {{ yuan(result.Total) }}</h2>
        <button
          v-if="result.Due"
          class="primary"
          :disabled="busy"
          @click="trial(true)"
        >
          模拟全额收款
        </button>
        <div v-else class="links">
          <CheckCircle2 />已结清 · 实收 {{ yuan(result.Received) }}
        </div>
      </article>
      <a :href="signup">创建自己的空白账本 <ArrowRight /></a>
    </div>
  </div>
</template>
<style scoped>
.site {
  max-width: 1140px;
  margin: auto;
  padding: 22px 36px 60px;
}
.bar,
.links,
.line,
.site a {
  display: flex;
  align-items: center;
  gap: 14px;
}
.bar,
.line {
  justify-content: space-between;
}
.links {
  gap: 24px;
}
.site a {
  color: var(--accent);
  text-decoration: none;
  width: fit-content;
  font-weight: 600;
  gap: 7px;
}
.site .logo {
  color: var(--ink);
  font-size: 20px;
}
.site .pill {
  background: #0671de;
  color: white;
  border-radius: 40px;
  padding: 10px 19px;
}
.hero,
.features {
  display: grid;
  grid-template-columns: 1.2fr 1fr;
  gap: 8%;
  align-items: center;
  margin: 9vh 0;
}
.site h1 {
  font-size: clamp(36px, 4.6vw, 66px);
  letter-spacing: -0.045em;
  line-height: 1.18;
  margin: 20px 0;
}
.site h2 {
  font-size: 20px;
}
.site p {
  color: var(--mute);
  font-size: 16px;
  line-height: 1.85;
  margin: 12px 0 24px;
}
.eyebrow,
.features svg {
  color: var(--accent);
}
.demo {
  background: var(--paper);
  border-radius: 30px;
  padding: 34px;
  box-shadow: 0 16px 60px #3177bb1c;
  border: 1px solid var(--line);
}
.demo header {
  margin-bottom: 26px;
  font-size: 18px;
}
.demo strong {
  font-size: 40px;
  display: block;
  letter-spacing: -0.04em;
  margin-bottom: 14px;
}
.demo a {
  margin-top: 20px;
}
.line {
  border-top: 1px solid var(--line);
  padding: 14px 0;
}
.features {
  grid-template-columns: repeat(3, 1fr);
  gap: 18px;
  align-items: stretch;
  margin: 0;
}
.features article {
  background: var(--paper);
  border-radius: 20px;
  margin: 0;
  padding: 26px;
}
.features svg {
  width: 26px;
  height: 26px;
}
.features p,
.site .foot {
  font-size: 14px;
  margin-bottom: 0;
}
.site .foot {
  text-align: center;
  margin-top: 38px;
}
.guide {
  max-width: 650px;
  margin: 72px auto;
}
.guide h1 {
  font-size: 36px;
}
.guide summary {
  cursor: pointer;
  font-size: 16px;
  font-weight: 600;
}
.guide article {
  margin: 16px 0;
  padding: 20px;
}
@media (max-width: 760px) {
  .site {
    padding: 18px;
  }
  .hero,
  .features {
    grid-template-columns: 1fr;
    gap: 20px;
  }
  .hero {
    margin: 56px 0 22px;
  }
  .links {
    gap: 12px;
  }
  .bar {
    flex-wrap: wrap;
  }
  .bar a {
    font-size: 13px;
  }
  .bar .pill {
    padding: 7px 12px;
  }
  .demo {
    padding: 24px;
  }
  .guide {
    margin: 40px auto;
  }
}
</style>
