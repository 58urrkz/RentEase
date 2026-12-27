<script setup lang="ts">
import { db as d, addr, yuan } from "../../data";
import { filter, match, show } from "../../stores/workspace";
</script>
<template>
  <button
    class="row"
    v-for="o in d.Repairs.filter((o) => match(addr(o.Room), o.Note)).reverse()"
    @click="show('维修记录', o)"
  >
    {{ addr(o.Room) }}<b>{{ o.Note }}</b
    >{{ o.Date }}<span>{{ o.Done ? yuan(o.Cost) : "待维修" }}</span>
  </button>
  <p v-if="!d.Repairs.length">暂无记录，可在房间详情中报修。</p>
</template>
