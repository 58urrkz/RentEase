<script setup lang="ts">
import { LogOut, X, Menu } from "lucide-vue-next";
import { db as d } from "../data";
import { menu, logout, go } from "../stores/workspace";
import { page, nav } from "../router";
</script>
<template>
  <aside :class="{ expanded: menu }">
    <div class="brand">
      <img src="/mark.svg" width="34" />租易居<button
        class="mobile"
        @click="menu = false"
      >
        <X />
      </button>
    </div>
    <button
      v-if="d.OrganizationID"
      @click="go('设置')"
      style="overflow-wrap: anywhere"
    >
      {{ d.Organizations?.find((o) => o.ID === d.OrganizationID)?.Name }}
    </button>
    <button v-for="[n, icon] in nav" :class="{ on: page === n }" @click="go(n)">
      <component :is="icon" />{{ n }}
    </button>
    <div class="profile">
      <b>{{ d.Me?.Name }}</b><small>{{ d.Me?.Role }}</small
      ><button title="退出登录" @click="logout"><LogOut /></button>
    </div>
  </aside>
  <nav>
    <button
      v-for="[n, icon] in [nav[0], nav[1], nav[3], nav[2]]"
      @click="go(n)"
      :class="{ on: page === n }"
    >
      <component :is="icon" />{{ n }}</button
    ><button @click="menu = true"><Menu />更多</button>
  </nav>
</template>
