<script setup lang="ts">
import ResidentManagement from "./ResidentManagement.vue";
import MeterDevices from "./MeterDevices.vue";
import ListingManager from "./ListingManager.vue";
import {
  ChevronRight,
  X,
  ArrowUpRight,
  Download,
  Paperclip,
} from "lucide-vue-next";
import {
  db as d,
  admin,
  write,
  api,
  guard,
  room,
  lease,
  active,
  addr,
  names,
  balance,
  deposit,
  due,
  yuan,
  sheet,
  headers,
  saveFile,
} from "../data";
import {
  detail,
  kind,
  filter,
  version,
  tasks,
  byLease,
  attach,
  contract,
  receipt,
  statement,
  alert,
  show,
  open,
} from "../stores/workspace";
function showIdentity(id: string) {
  guard(async () => alert(await api(`identity?id=${id}`, {}, "single")));
}
</script>
<template>
  <div class="veil" v-if="kind" @click.self="kind = ''">
    <section class="panel">
      <header>
        <h2>{{ kind }}</h2>
        <button @click="kind = ''"><X /></button>
      </header>
      <template v-if="kind === '管理房源'"
        ><button
          class="row"
          v-for="o in [
            '房源',
            '批量建房',
            '复制楼层',
            '费率',
            '公摊',
            '导入',
          ] as const"
          @click="open(o)"
        >
          {{ o === "房源" ? "单独添加房间" : o }}<ArrowUpRight /></button
        ><button @click="guard(() => sheet('导入模板', [headers]))">
          下载 Excel 模板
        </button></template
      >
      <template v-if="kind === '待办提醒'"
        ><button
          class="row"
          v-for="t in tasks"
          @click="t.repair ? show('维修记录', t.repair) : show('租约详情', t.l)"
        >
          {{ addr((t.repair ?? t.l).Room) }} {{ t.t }}
        </button>
        <p v-if="!tasks.length">今天没有待办</p></template
      >
      <template v-if="kind === '房间详情' && detail && 'Building' in detail"
        ><h1>{{ addr(detail.ID) }}</h1>
        <p>
          {{ detail.Layout }}　{{ detail.Area }} ㎡ · {{ yuan(detail.Rent) }} /
          月
        </p>
        <div class="actions">
          <button
            v-if="write && !active(detail)"
            class="primary"
            @click="open('入住', detail)"
          >
            登记入住</button
          ><button v-if="write" @click="open('报修', detail)">报修</button
          ><button v-if="admin" @click="open('房源', detail)">编辑房源</button>
        </div>
        <ListingManager
          v-if="admin && d.OrganizationID"
          :key="detail.ID"
          :room="detail"
        />
        <h3>入住记录</h3>
        <button
          class="row"
          v-for="l in d.Leases.filter((l) => l.Room === detail?.ID).reverse()"
          @click="show('租约详情', l)"
        >
          {{ names(l) }} · {{ l.Closed ? "已退租" : "在租" }} <ChevronRight />
        </button>
        <h3>维修记录</h3>
        <button
          class="row"
          v-for="o in d.Repairs.filter((o) => o.Room === detail?.ID)"
          @click="show('维修记录', o)"
        >
          {{ o.Note }} {{ o.Done ? "已完成" : "处理中" }}
        </button>
        <h3>抄表历史</h3>
        <p>水价 {{ detail.Water }} · 电价 {{ detail.Power }}</p>
        <article
          v-for="m in d.Meters.filter((m) => m.Room === detail?.ID).reverse()"
        >
          {{ m.Date }} · {{ m.Kind }}
          <p>
            水 {{ m.Water / 1000 }}（+{{ m.WUsed / 1000 }}） · 电
            {{ m.Power / 1000 }}（+{{ m.PUsed / 1000 }}）
          </p>
          <button v-if="m.ID && write" @click="show('抄表凭证', m)">
            表照与附件
          </button>
        </article></template
      >
      <template v-if="kind === '租客档案' && detail && 'Phone' in detail"
        ><h2>{{ detail.Name }}</h2>
        <p>{{ detail.Phone }}　{{ detail.Note }}</p>
        <button v-if="admin && detail.Card" @click="showIdentity(detail.ID)">
          查看证件号</button
        ><button
          class="row"
          v-for="l in d.Leases.filter((l) =>
            l.People?.includes(detail?.ID ?? ''),
          )"
          @click="show('租约详情', l)"
        >
          {{ addr(l.Room) }} {{ l.Start }} {{ l.Closed ? "已退租" : "在租" }}
        </button></template
      >
      <template v-if="kind === '租约详情' && detail && 'People' in detail"
        ><h2>{{ addr(detail.Room) }} · {{ names(detail) }}</h2>
        <p>
          {{ detail.Start }} — {{ detail.Closed || detail.End }} · 每
          {{ detail.Cycle }} 个月付
        </p>
        <article>
          待收 {{ yuan(due(detail)) }}　押金余额 {{ yuan(deposit(detail)) }}
        </article>
        <div class="actions">
          <button class="primary" @click="byLease(detail)">查看账单</button
          ><template v-if="write"
            ><button
              v-if="!detail.Closed"
              v-for="o in [
                '抄表',
                '换表',
                '出账',
                '续签调租',
                '换房',
                '退租',
              ] as const"
              @click="open(o, detail)"
            >
              {{ o }}</button
            ><button @click="open('杂费', detail)">新增杂费</button
            ><button
              v-if="admin && deposit(detail)"
              @click="open('退押金', detail)"
            >
              退押金
            </button></template
          >
          <button v-if="detail.Closed" @click="statement(detail)">
            退租结算单
          </button>
        </div>
        <ResidentManagement
          v-if="admin && d.OrganizationID"
          :key="detail.ID"
          :lease="detail"
        />
        <MeterDevices
          v-if="admin && d.OrganizationID && !detail.Closed"
          :key="detail.ID"
          :lease="detail.ID"
        />
        <h3>合同版本</h3>
        <select v-model="version">
          <option v-for="(v, i) in detail.Versions" :value="i">
            {{ v.From }} 起 · {{ yuan(v.Rent) }} / 月
          </option></select
        ><button @click="contract(detail)">预览合同</button>
        <p>交接清单　{{ detail.Inventory }}</p>
        <button @click="show('房间详情', room(detail.Room))">
          房间与维修记录
        </button></template
      >
      <template v-if="kind === '账单详情' && detail && 'Lines' in detail"
        ><h2>{{ addr(lease(detail.Lease).Room) }} · {{ detail.Kind }}</h2>
        <p>{{ detail.From }} — {{ detail.To }}</p>
        <article v-for="line in detail.Lines">
          <header>
            {{ line.Name }} <b>{{ yuan(line.Amount) }}</b>
          </header>
        </article>
        <h3>待结 {{ yuan(balance(detail)) }}</h3>
        <div class="actions">
          <button @click="receipt(detail)">账单预览</button
          ><button
            v-if="write && balance(detail) > 0"
            class="primary"
            @click="open('收款', detail)"
          >
            登记收款</button
          ><template v-if="admin"
            ><button
              v-if="balance(detail) > 0"
              v-for="o in ['减免', '押金抵扣'] as const"
              @click="open(o, detail)"
            >
              {{ o }}</button
            ><button v-if="balance(detail) < 0" @click="open('退款', detail)">
              退款
            </button></template
          >
        </div>
        <button
          class="row"
          v-for="e in d.Entries.filter((e) => e.Bill === detail?.ID)"
          @click="show('流水详情', e)"
        >
          {{ e.Date }} {{ e.Kind }} {{ yuan(e.Amount) }}
        </button></template
      >
      <template v-if="kind === '流水详情' && detail && 'Reverse' in detail"
        ><p>
          {{ detail.Actor }} · {{ detail.Kind }} · {{ detail.Method }}
          {{ yuan(detail.Amount) }} {{ detail.Note }}
        </p>
        <button
          v-if="admin && !detail.Reverse && detail.Kind !== '收押金'"
          @click="open('冲正', detail)"
        >
          冲正流水
        </button></template
      >
      <template v-if="kind === '维修记录' && detail && 'Done' in detail"
        ><h3>{{ addr(detail.Room) }}</h3>
        <p>{{ detail.Note }}</p>
        <button v-if="write && !detail.Done" @click="open('完工', detail)">
          记录维修费用并完工
        </button></template
      >
      <template v-if="detail && write"
        ><h3>附件</h3>
        <label class="upload"
          ><Paperclip />上传照片或 PDF<input
            type="file"
            accept="image/png,image/jpeg,application/pdf"
            @change="attach"
            hidden /></label
        ><button
          class="row"
          v-for="f in d.Files.filter((f) => f.Target === detail?.ID)"
          @click="
            guard(async () =>
              saveFile(await api(`download?id=${f.ID}`, {}, 'blob'), f.Name),
            )
          "
        >
          {{ f.Name }}<Download /></button
      ></template>
    </section>
  </div>
</template>
