<script setup lang="ts">
import { ChevronRight, X, Download } from "lucide-vue-next";
import {
  admin,
  today,
  lease,
  addr,
  names,
  balance,
  yuan,
  sum,
} from "../../data";
import {
  filter,
  focusLease,
  bills,
  exportBills,
  show,
} from "../../stores/workspace";
</script>
<template>
  <header>
    <select v-model="filter">
      <option v-for="s in ['待收', '逾期', '待退', '已结清', '全部']">
        {{ s }}
      </option></select
    ><button v-if="focusLease" @click="focusLease = ''">
      清除合同筛选 <X /></button
    ><button v-if="admin" @click="exportBills"><Download />Excel</button>
  </header>
  <h3>
    {{ bills.length }} 笔 · 待结净额
    {{ yuan(sum(bills, (b) => balance(b))) }}
  </h3>
  <button v-for="b in bills" class="row" @click="show('账单详情', b)">
    <b>{{ addr(lease(b.Lease).Room) }}</b>{{ names(lease(b.Lease))
    }}<small>{{ b.Date }}　{{ b.Kind }}</small
    ><b :class="{ warn: balance(b) && b.Date < today }">{{
      balance(b) ? yuan(balance(b)) : "已结清"
    }}</b
    ><ChevronRight />
  </button>
  <p v-if="!bills.length">此分类暂无账单</p>
</template>
