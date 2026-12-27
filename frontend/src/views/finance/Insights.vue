<script setup lang="ts">
import { ref, computed } from "vue";
import { db, active, yuan, addr, today, lease, balance, sum } from "../../data";
import { show } from "../../stores/workspace";
const props = defineProps<{ month: string }>();
const mode = ref("收支变化");
const months = computed(() => {
  const [year, month] = props.month.split("-").map(Number);
  const totals = [];
  for (let i = 5; i >= 0; i--) {
    const period = new Date(Date.UTC(year, month - 1 - i, 1))
      .toISOString()
      .slice(0, 7);
    const received = sum(
      db.value.Entries.filter(
        (e) => e.Date.startsWith(period) && ["收款", "退款"].includes(e.Kind),
      ),
    );
    const repairs = sum(
      db.value.Repairs.filter((r) => r.Done && r.Date.startsWith(period)),
      (r) => r.Cost,
    );
    totals.push({ period, received, repairs, net: received - repairs });
  }
  return totals;
});
const peak = computed(() =>
  Math.max(1, ...months.value.map((m) => Math.abs(m.net))),
);
const change = computed(() => {
  const a = months.value.at(-1),
    b = months.value.at(-2);
  if (!a || !b) return "暂无对照月份";
  const net = a.net - b.net,
    receipts = a.received - b.received,
    repair = a.repairs - b.repairs;
  const diff = (n: number) =>
    n === 0 ? "持平" : (n > 0 ? "增加" : "减少") + yuan(Math.abs(n));
  return (
    a.period +
    " 净收款 " +
    yuan(a.net) +
    "，较上月" +
    diff(net) +
    "。收款扣除退款后" +
    diff(receipts) +
    "，维修支出" +
    diff(repair) +
    "。"
  );
});
const overdue = computed(() =>
  db.value.Bills.filter((b) => b.Date < today && balance(b) > 0).sort((a, b) =>
    a.Date.localeCompare(b.Date),
  ),
);
const vacant = computed(() =>
  db.value.Rooms.filter((r) => !r.Archived && !active(r)).sort(
    (a, b) => b.Rent - a.Rent,
  ),
);
const expiring = computed(() =>
  db.value.Leases.filter(
    (l) => !l.Closed && Date.parse(l.End) - Date.parse(today) <= 30 * 86400000,
  ).sort((a, b) => a.End.localeCompare(b.End)),
);
</script>
<template>
  <article class="insights">
    <header><b>经营分析助手</b><small>基于当前账本计算</small></header>
    <div class="actions">
      <button
        v-for="item in ['收支变化', '优先催收', '空房情况', '续租提醒']"
        :class="{ on: mode === item }"
        @click="mode = item"
      >
        {{ item }}
      </button>
    </div>
    <template v-if="mode === '收支变化'">
      <p>{{ change }}</p>
      <div class="chart" v-for="m in months" :key="m.period">
        <small>{{ m.period }}</small>
        <div>
          <div
            :class="{ negative: m.net < 0 }"
            :style="{ width: (Math.abs(m.net) * 100) / peak + '%' }"
          ></div>
        </div>
        <span>{{ yuan(m.net) }}</span>
      </div>
      <small
        >按收款与维修日期计算，不含押金。未结束的月份仅统计已登记数据。</small
      >
    </template>
    <template v-if="mode === '优先催收'">
      <p>
        截至 {{ today }}，逾期 {{ overdue.length }} 笔，待收
        {{ yuan(sum(overdue, (b) => balance(b))) }}。优先列出最早到期的五笔。
      </p>
      <button
        class="row"
        v-for="b in overdue.slice(0, 5)"
        @click="show('账单详情', b)"
      >
        {{ b.Date }} · {{ addr(lease(b.Lease).Room)
        }}<b>{{ yuan(balance(b)) }}</b>
      </button>
    </template>
    <template v-if="mode === '空房情况'">
      <p>
        当前空置 {{ vacant.length }} 间，按挂牌价估算，全部出租每月可增加
        {{ yuan(sum(vacant, (r) => r.Rent)) }}。以下按挂牌价从高到低列出。
      </p>
      <button
        class="row"
        v-for="r in vacant.slice(0, 5)"
        @click="show('房间详情', r)"
      >
        {{ addr(r.ID) }}<b>{{ yuan(r.Rent) }}</b>
      </button>
    </template>
    <template v-if="mode === '续租提醒'">
      <p>
        已到期或未来 30 天内到期且未退租的合同共
        {{ expiring.length }} 份。请与租客确认续租意向。
      </p>
      <button
        class="row"
        v-for="l in expiring.slice(0, 5)"
        @click="show('租约详情', l)"
      >
        {{ addr(l.Room) }}<b>{{ l.End }}</b>
      </button>
    </template>
  </article>
</template>
<style scoped>
.insights .actions,
.insights header {
  flex-wrap: wrap;
  margin-bottom: 12px;
}
.chart {
  display: grid;
  grid-template-columns: 65px minmax(20px, 1fr) auto;
  align-items: center;
  gap: 12px;
  margin: 8px 0;
}
.chart > div {
  background: var(--line);
  border-radius: 6px;
}
.chart > div > div {
  height: 10px;
  border-radius: 6px;
  background: var(--accent);
}
.chart .negative {
  background: #c9533a;
}
</style>
