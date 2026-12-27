<script setup lang="ts">
import Dashboard from "../dashboard/Dashboard.vue";
import NoticeInbox from "../../components/NoticeInbox.vue";
import BatchPanel from "./BatchPanel.vue";
import { LayoutGrid, List, ChevronRight, Building2 } from "lucide-vue-next";
import { db as d, admin, today, active, names, due, yuan } from "../../data";
import {
  building,
  view,
  status,
  buildings,
  repair,
  soon,
  visible,
  floors,
  show,
  open,
} from "../../stores/workspace";
const views = [
  ["卡片", LayoutGrid],
  ["表格", List],
] as const;
</script>
<template>
  <Dashboard />
  <article
    v-for="v in d.Viewings?.filter((x) => x.Status === '待联系')"
    :key="v.ID"
  >
    <header>
      看房预约 · {{ v.Day }} {{ v.Slot
      }}<button
        @click="
          show(
            '房间详情',
            d.Rooms.find((r) => r.ID === v.Room),
          )
        "
      >
        查看预约
      </button>
    </header>
  </article>
  <article v-if="admin && d.OrganizationID && !d.Bills.length">
    <header>
      <b>{{ d.Rooms.length ? "下一步 · 登记入住" : "第一步 · 添加房源" }}</b><a
        href="/help"
        target="_blank"
        >出账指南</a
      >
    </header>
    <p>
      {{
        d.Rooms.length
          ? "选择空房并登记入住，核对租金、起租日和初始读数，确认保存后生成首期账单。"
          : "点击添加房源，填写楼栋和月租。接着登记一次入住，即可生成首张账单。"
      }}
    </p>
  </article>
  <NoticeInbox :items="d.Notices" @update="d.Notices = $event" />
  <article
    v-for="r in d.Requests?.filter((x) => x.Status === '待处理')"
    :key="r.ID"
  >
    <header>
      租客申请 · {{ r.Kind
      }}<button
        @click="
          show(
            '租约详情',
            d.Leases.find((l) => l.ID === r.Lease),
          )
        "
      >
        查看申请
      </button>
    </header>
  </article>
  <BatchPanel />
  <header class="tools">
    <select v-model="building">
      <option value="">全部楼栋</option>
      <option v-for="b in buildings">{{ b }}</option>
    </select>
    <div class="seg">
      <button
        v-for="[n, icon] in views"
        :key="n"
        :aria-pressed="view === n"
        :class="{ chosen: view === n }"
        @click="view = n"
      >
        <component :is="icon" />{{ n }}
      </button>
    </div>
  </header>
  <header>
    <div class="actions">
      <button
        v-for="s in ['全部', '在租', '空置', '待收', '临期', '维修']"
        :class="{ on: status === s }"
        @click="status = s"
      >
        {{ s }}
      </button>
    </div>
    <button v-if="admin" @click="show('管理房源')">
      管理房源 <ChevronRight />
    </button>
  </header>
  <div v-if="!visible.length" class="empty">
    <Building2 />
    <h3>{{ d.Rooms.length ? "没有匹配的房间" : "从第一栋楼开始" }}</h3>
    <p>
      {{
        d.Rooms.length
          ? "试试其他条件"
          : "按楼层批量创建房间，或导入已有的 Excel 台账。"
      }}
    </p>
    <button
      v-if="admin && !d.Rooms.length"
      class="primary"
      @click="open('批量建房')"
    >
      创建楼栋
    </button>
  </div>
  <template v-else>
    <section v-for="[title, rooms] in floors">
      <h3>
        {{ title }} <small>{{ rooms.length }} 间</small>
      </h3>
      <div :class="view === '表格' ? 'table' : 'cards'">
        <button v-for="r in rooms" class="room" @click="show('房间详情', r)">
          <header>
            <b>{{ r.No }}</b><span :class="active(r) ? 'green' : 'blue'">{{
              active(r) ? "在租" : "空置"
            }}</span>
          </header>
          <div>
            {{ active(r) ? names(active(r)) : r.Layout || "可入住" }}
          </div>
          <small
            >{{
              yuan(
                active(r)
                  ?.Versions?.filter((v) => v.From <= today)
                  .at(-1)?.Rent ?? r.Rent,
              )
            }}
            / 月</small
          >
          <div class="flags">
            <em class="debt" v-if="due(active(r))"
              >待收 {{ yuan(due(active(r))) }}</em
            ><em v-if="soon(active(r))">临期</em
            ><em class="fix" v-if="repair(r)">维修</em>
          </div>
        </button>
      </div>
    </section>
  </template>
</template>
