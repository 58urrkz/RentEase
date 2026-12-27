<script setup lang="ts">
import { yuan } from "../../data";
import { all, occupied, amount } from "../../stores/workspace";
</script>
<template>
  <section class="metrics">
    <div>
      <small>房间总数</small><strong>{{ all.length }} <em>间</em></strong>
    </div>
    <div>
      <small>出租率</small
      ><strong
        >{{ all.length ? ((occupied.length * 100) / all.length).toFixed(1) : 0
        }}<em> %</em></strong
      >
    </div>
    <div>
      <small>空置房间</small
      ><strong>{{ all.length - occupied.length }} <em>间</em></strong>
    </div>
    <div>
      <small>累计待收</small><strong class="blue">{{ yuan(amount) }}</strong>
    </div>
  </section>
</template>
