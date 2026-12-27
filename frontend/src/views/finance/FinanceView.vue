<script setup lang="ts">
import Insights from "./Insights.vue";
import { db as d, lease, active, addr, balance, yuan, sum } from "../../data";
import {
  month,
  filter,
  entries,
  costs,
  cash,
  show,
} from "../../stores/workspace";
</script>
<template>
  <input type="month" v-model="month" />
  <Insights v-if="month" :month="month" />
  <section class="metrics">
    <div
      v-for="[k, v] in [
        ['实际收款', cash],
        ['维修支出', sum(costs, (e) => e.Cost)],
        [
          '本月账单未收',
          sum(
            d.Bills.filter((b) => b.Date.startsWith(month)),
            (b) => Math.max(0, balance(b)),
          ),
        ],
        [
          '押金变动',
          sum(entries, (e) =>
            !e.Bill ? e.Amount : e.Kind === '押金抵扣' ? -e.Amount : 0,
          ),
        ],
      ]"
    >
      <small>{{ k }}</small><strong>{{ yuan(+v) }}</strong>
    </div>
  </section>
  <article>
    月度净收款（扣除维修，不含押金）　{{
      yuan(cash - sum(costs, (e) => e.Cost))
    }}
  </article>
  <article>
    当前空房每月挂牌租金合计　{{
      yuan(
        sum(
          d.Rooms.filter((r) => !r.Archived && !active(r)),
          (r) => r.Rent,
        ),
      )
    }}
  </article>
  <article>
    当前空置率　{{
      d.Rooms.some((r) => !r.Archived)
        ? (
            (100 * d.Rooms.filter((r) => !r.Archived && !active(r)).length) /
            d.Rooms.filter((r) => !r.Archived).length
          ).toFixed(1) + "%"
        : "—"
    }}
  </article>
  <h3>收支流水</h3>
  <button
    class="row"
    v-for="e in [...entries].reverse()"
    @click="show('流水详情', e)"
  >
    {{ e.Date }} <b>{{ addr(lease(e.Lease).Room) }}</b>{{
      e.Reverse ? "冲正 · " : ""
    }}{{ e.Kind }} {{ e.Method }} <span>{{ yuan(e.Amount) }}</span>
  </button>
  <button v-for="o in costs" class="row" @click="show('维修记录', o)">
    {{ addr(o.Room) }} {{ o.Note }} <b>维修支出 {{ yuan(o.Cost) }}</b>
  </button>
  <h3>当月未结</h3>
  <button
    v-for="b in d.Bills.filter((b) => b.Date.startsWith(month) && balance(b))"
    class="row"
    @click="show('账单详情', b)"
  >
    {{ addr(lease(b.Lease).Room) }} {{ b.Kind }} {{ yuan(balance(b)) }}
  </button>
</template>
