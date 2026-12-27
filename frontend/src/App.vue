<script setup lang="ts">
import LoginView from "./views/login/LoginView.vue";
import Navigation from "./layouts/Navigation.vue";
import RoomView from "./views/room/RoomView.vue";
import TenantView from "./views/tenant/TenantView.vue";
import ContractView from "./views/contract/ContractView.vue";
import BillView from "./views/bill/BillView.vue";
import RepairView from "./views/repair/RepairView.vue";
import FinanceView from "./views/finance/FinanceView.vue";
import SettingsView from "./views/settings/SettingsView.vue";
import Details from "./components/Details.vue";
import Editor from "./components/Editor.vue";
import { Search, Plus, Bell, X } from "lucide-vue-next";
import { db as d, admin, api, guard, picture, word } from "./data";
import {
  building,
  search,
  loaded,
  edit,
  item,
  doc,
  docType,
  paper,
  buildings,
  tasks,
  done,
  print,
  show,
  open,
} from "./stores/workspace";
import { page } from "./router";
function savePicture() {
  const element = paper.value;
  if (element) guard(() => picture(element));
}
guard(async () => {
  try {
    await api("state");
  } catch {
  } finally {
    loaded.value = true;
  }
});
</script>
<template>
  <div v-if="!loaded" class="center">正在连接账本…</div>
  <LoginView v-else-if="!d.Me" />
  <template v-else>
    <Navigation />
    <main>
      <header class="top">
        <h1>{{ page === "房源" ? "我的房源" : page }}</h1>
        <div class="actions">
          <label class="search" v-if="!['设置', '统计'].includes(page)"
            ><Search /><input v-model="search" placeholder="搜索房号、租客"
          /></label>
          <button class="bell" title="待办提醒" @click="show('待办提醒')">
            <Bell /><i v-if="tasks.length"></i>
          </button>
          <button
            class="primary"
            v-if="admin && page === '房源'"
            @click="open('批量建房')"
          >
            <Plus />添加房源
          </button>
        </div>
      </header>
      <RoomView v-if="page === '房源'" />
      <TenantView v-if="page === '租客'" />
      <ContractView v-if="page === '合同'" />
      <BillView v-if="page === '账单'" />
      <RepairView v-if="page === '维修'" />
      <FinanceView v-if="page === '统计'" />
      <SettingsView v-if="page === '设置'" />
    </main>
    <Details />
    <Editor
      v-if="edit"
      :op="edit"
      :item="item"
      :building="building || buildings[0]"
      @close="edit = ''"
      @done="done"
    />
    <div class="veil" v-if="doc">
      <section class="panel">
        <header>
          <h2>打印预览</h2>
          <button @click="doc = ''"><X /></button>
        </header>
        <pre ref="paper">{{ doc }}</pre>
        <footer v-if="admin">
          <button @click="print">打印 / PDF</button
          ><button
            v-if="docType === '房屋租赁合同'"
            @click="guard(() => word(doc))"
          >
            Word</button
          ><button v-else @click="savePicture">保存图片</button>
        </footer>
      </section>
    </div>
  </template>
</template>
