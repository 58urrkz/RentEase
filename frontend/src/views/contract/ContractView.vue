<script setup lang="ts">
import { ChevronRight } from "lucide-vue-next";
import { db as d, addr, names } from "../../data";
import { filter, match, days, soon, show } from "../../stores/workspace";
</script>
<template>
  <button
    class="row"
    v-for="l in d.Leases.filter((l) => match(addr(l.Room), names(l))).reverse()"
    @click="show('租约详情', l)"
  >
    <b>{{ addr(l.Room) }}</b>{{ names(l)
    }}<small>{{ l.Start }} — {{ l.Closed || l.End }}</small
    ><span :class="{ warn: soon(l) }">{{
      l.Closed ? "已退租" : days(l) <= 0 ? "已到期" : "履约中"
    }}</span
    ><ChevronRight />
  </button>
  <p v-if="!d.Leases.length">暂无合同，请先登记入住。</p>
</template>
