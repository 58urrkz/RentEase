<script setup lang="ts">
import { computed, ref } from "vue";
import { api, busy, guard, db, yuan } from "../data";
import { ElMessage } from "element-plus";
const s = computed(() => db.value.Subscription);
const coupon = ref("");
import type { Schema } from "../types/ledger";
function submit(
  ...[Op, item]:
    | ["下单", Schema["Plan"]]
    | ["试用", Schema["Plan"]]
    | ["支付", Schema["ServiceOrder"]]
    | ["取消", Schema["ServiceOrder"]]
) {
  if (
    Op === "支付" &&
    !confirm("模拟支付 " + yuan(item.Amount) + "，不会扣款。确认继续？")
  )
    return;
  if (Op === "试用" && !confirm("每个组织仅可试用一次。确认开始？")) return;
  guard(async () => {
    await api(
      "subscription",
      Op === "试用" || Op === "下单"
        ? {
            Op,
            Tier: item.Tier,
            Revision: item.Revision,
            Key: crypto.randomUUID(),
            Coupon: Op === "下单" ? coupon.value : "",
          }
        : { Op, ID: item.ID },
    );
    if (Op === "下单") coupon.value = "";
    ElMessage.success(
      Op === "下单" ? "已创建订单，请在下方核对金额" : "操作成功",
    );
  });
}
</script>
<template>
  <article v-if="s">
    <details>
      <summary>会员与订单 · {{ s.Current.Label }}</summary>
      <p v-if="s.Until">当前权益至 {{ s.Until }} UTC</p>
      <p>
        房间 {{ s.Rooms }} / {{ s.Current.Rooms }}　成员 {{ s.Members }} /
        {{ s.Current.Members }}　附件 {{ (s.Bytes / 1048576).toFixed(1) }} /
        {{ s.Current.Storage }} MB
      </p>
      <small
        >本机演示价格，每期 30
        天，不会实际扣款。同级续费顺延，升级立即生效，原套餐有效期不变。到期保留历史数据。</small
      >
      <label
        >优惠码（可选）<input
          v-model.trim="coupon"
          maxlength="32"
          placeholder="下单后核对优惠金额"
      /></label>
      <div v-for="p in s.Plans" :key="p.Tier" class="plan">
        <header>
          <b>{{ p.Label }}</b><strong>{{ yuan(p.Price) }} / 期</strong>
        </header>
        <p>{{ p.Rooms }} 间 · {{ p.Members }} 人 · {{ p.Storage }} MB</p>
        <div class="actions" v-if="p.Tier > 0 && p.Tier >= s.Current.Tier">
          <button
            v-if="p.Trial && !s.TrialUsed && !s.Current.Tier"
            :disabled="busy"
            @click="submit('试用', p)"
          >
            试用 {{ p.Trial }} 天
          </button>
          <button
            class="primary"
            :disabled="busy || !s.Simulation"
            @click="submit('下单', p)"
          >
            {{ p.Tier === s.Current.Tier ? "续费" : "选择" }}{{ p.Label }}
          </button>
        </div>
      </div>
      <h3>服务订单</h3>
      <small>待支付订单 30 分钟有效，优惠额度以支付时为准。</small>
      <div v-for="o in s.Orders" :key="o.ID" class="plan">
        <header>
          <b
            >{{ s.Plans?.find((p) => p.Tier === o.Tier)?.Label }} ·
            {{ o.Status }}</b
          >{{ yuan(o.Amount) }}
        </header>
        <small>{{ o.Created }} UTC · {{ o.ID }}</small>
        <p v-if="o.Ends">{{ o.Starts }} 至 {{ o.Ends }} UTC</p>
        <p v-if="o.Coupon">
          {{ o.Coupon }} · 优惠 {{ yuan(o.Price - o.Amount) }} · 赠
          {{ o.Bonus }} 天
        </p>
        <div v-if="o.Status === '待支付'" class="actions">
          <button
            v-if="s.Simulation"
            :disabled="busy"
            class="primary"
            @click="submit('支付', o)"
          >
            模拟支付 {{ yuan(o.Amount) }}
          </button>
          <button :disabled="busy" @click="submit('取消', o)">取消订单</button>
        </div>
      </div>
    </details>
  </article>
</template>
<style scoped>
summary {
  cursor: pointer;
  font-weight: 600;
}
.plan {
  border-top: 1px solid var(--line);
  padding: 16px 0;
  overflow-wrap: anywhere;
}
header,
.actions {
  flex-wrap: wrap;
}
label {
  margin: 16px 0;
}
</style>
