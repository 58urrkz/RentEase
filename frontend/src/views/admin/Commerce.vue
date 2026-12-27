<script setup lang="ts">
import { ref } from "vue";
import Reconciliation from "./Reconciliation.vue";
defineEmits<{ expired: [] }>();
import { busy, yuan } from "../../data";
import type { Schema, AdminRequest } from "../../types/ledger";
type Plan = Schema["Plan"];
const props = defineProps<{
  info: Schema["Commerce"];
  request: AdminRequest;
}>();
const edit = ref<Plan>();
const campaign = ref({
  Code: "",
  Discount: 500,
  Capacity: 10,
  Days: 7,
  Bonus: 0,
});
const tab = ref("订单");
function refund(ID: string) {
  if (confirm("确认模拟全额退款并撤销该期权益？优惠码不会返还。"))
    props.request("refund", { ID });
}
function save() {
  if (edit.value && confirm("额度调整将立即影响当前用户。确认保存？"))
    props.request("plan", { Plan: edit.value });
}
</script>
<template>
  <p>以下为模拟交易，与房东租金分账。金额不代表真实收入。</p>
  <article>
    <header>
      累计支付 <b>{{ yuan(info.Paid) }}</b>
    </header>
    <header>
      累计退款 <b>{{ yuan(info.Refunded) }}</b>
    </header>
    <header>
      净额 <b>{{ yuan(info.Paid - info.Refunded) }}</b>
    </header>
    <header>
      流水与订单差额 <b>{{ yuan(info.Difference) }}</b>
    </header>
  </article>
  <div class="actions">
    <button
      v-for="t in ['订单', '流水', '逐单对账', '账单比对', '套餐', '优惠活动']"
      :key="t"
      :disabled="busy"
      :class="{ on: tab === t }"
      @click="tab = t"
    >
      {{ t }}
    </button>
  </div>
  <Reconciliation
    v-if="tab === '逐单对账' || tab === '账单比对'"
    :key="tab"
    :daily="tab === '账单比对'"
    :info="info"
    @expired="$emit('expired')"
  />
  <template v-if="tab === '订单'">
    <article v-for="o in info.Orders">
      <header>
        <b
          >{{ info.Plans?.find((p) => p.Tier === o.Tier)?.Label }} ·
          {{ o.Status }} · {{ yuan(o.Amount) }}</b
        ><small>{{ o.Created }} UTC</small>
      </header>
      <p>订单 {{ o.ID }}</p>
      <small>组织 {{ o.Org }}</small>
      <button
        v-if="o.Status === '已支付'"
        :disabled="busy"
        @click="refund(o.ID)"
      >
        模拟退款
      </button>
    </article></template
  >
  <template v-if="tab === '流水'">
    <article v-for="f in info.Payments">
      <header>
        {{ f.Kind }} · {{ yuan(f.Amount) }} <small>{{ f.Created }} UTC</small>
      </header>
      <small>订单 {{ f.Order }}</small>
    </article>
  </template>
  <template v-if="tab === '套餐'">
    <article v-for="p in info.Plans">
      <header>
        <b>{{ p.Label }} · {{ yuan(p.Price) }} / 30 天</b
        ><button @click="edit = { ...p }">编辑</button>
      </header>
      <p>
        {{ p.Rooms }} 间 · {{ p.Members }} 人 · {{ p.Storage }} MB · 试用
        {{ p.Trial }} 天
      </p>
      <form
        v-if="edit && edit.Tier === p.Tier && edit.Revision === p.Revision"
        @submit.prevent="save"
      >
        <label
          >价格（分）<input
            type="number"
            required
            :disabled="!edit.Tier"
            v-model.number="edit.Price"
        /></label>
        <label
          >试用天数<input
            type="number"
            required
            :disabled="!edit.Tier"
            v-model.number="edit.Trial"
        /></label>
        <label
          >房间数<input type="number" required v-model.number="edit.Rooms"
        /></label>
        <label
          >成员数<input type="number" required v-model.number="edit.Members"
        /></label>
        <label
          >附件容量（MB）<input
            type="number"
            required
            v-model.number="edit.Storage"
        /></label>
        <button class="primary" :disabled="busy">保存套餐</button>
      </form>
    </article></template
  >
  <template v-if="tab === '优惠活动'">
    <article>
      <form @submit.prevent="request('promotion', { Campaign: campaign })">
        <label
          >优惠码<input
            required
            pattern="[a-zA-Z0-9_\-]{4,32}"
            placeholder="4 至 32 位字母、数字、横线或下划线"
            v-model.trim="campaign.Code"
        /></label>
        <label
          >优惠金额（分）<input
            type="number"
            required
            min="1"
            v-model.number="campaign.Discount"
        /></label>
        <label
          >总名额<input
            type="number"
            required
            min="1"
            v-model.number="campaign.Capacity"
        /></label>
        <label
          >有效天数<input
            type="number"
            required
            min="1"
            v-model.number="campaign.Days"
        /></label>
        <label
          >支付成功赠送天数<input
            type="number"
            required
            min="0"
            max="90"
            v-model.number="campaign.Bonus"
        /></label>
        <button class="primary" :disabled="busy">创建活动</button>
      </form>
    </article>
    <article v-for="c in info.Campaigns">
      <header>
        {{ c.Code }} · 减 {{ yuan(c.Discount) }} · 赠 {{ c.Bonus }} 天
        <small>已用 {{ c.Used }} / {{ c.Capacity }}</small>
      </header>
      <small>截至 {{ c.Expires }} UTC</small>
      <button
        v-if="c.Enabled"
        :disabled="busy"
        @click="request('disable-promotion', { ID: c.Code })"
      >
        结束活动
      </button>
      <p v-else>已结束</p>
    </article></template
  >
</template>
<style scoped>
header,
.actions {
  flex-wrap: wrap;
}
article {
  overflow-wrap: anywhere;
}
</style>
