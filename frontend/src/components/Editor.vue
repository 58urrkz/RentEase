<script setup lang="ts">
import MeterAssist from "./MeterAssist.vue";
import { ref } from "vue";
import { X, Plus, Trash2 } from "lucide-vue-next";
import {
  db,
  api,
  guard,
  busy,
  today,
  fen,
  qty,
  active,
  last,
  room,
  addr,
  next,
  balance,
  deposit,
  yuan,
  sum,
  imported,
} from "../data";
import type {
  Action,
  Bill,
  EditorItem,
  EditorOp,
  Room,
  Schema,
} from "../types/ledger";
import type { Workspace } from "../stores/session";
const props = defineProps<{
  op: EditorOp;
  item?: EditorItem;
  building: string;
}>();
const emit = defineEmits(["close", "done"]);
const op = props.op,
  x = props.item,
  d = db.value;
const l = x && "People" in x ? x : active(x);
const r: Partial<Room> = x && "No" in x ? x : (l && room(l.Room)) || {};
const m = last(r.ID);
const newLease = ["入住", "换房"].includes(op),
  reading = ["抄表", "换表", "退租", "换房"].includes(op);
const payment = ["收款", "减免", "退款", "押金抵扣", "退押金"].includes(op);
const date = new Date(today);
date.setUTCFullYear(date.getUTCFullYear() + 1);
const v = ref({
  Name: "",
  Role: "经办" as "只读" | "经办",
  Room: "",
  Source: "",
  Note: "",
  OldWater: "",
  OldPower: "",
  Override: r.Override,
  Building: r.Building || props.building || "",
  Floor: r.Floor || "1",
  No: r.No,
  Layout: r.Layout || "一室一厅",
  Area: r.Area,
  Water: r.Water || "3",
  Power: r.Power || "0.6",
  Rent: (r.Rent || 0) / 100,
  Deposit: 0,
  Start: today,
  Date: op === "续签调租" && l ? next(l) : today,
  End: date.toISOString().slice(0, 10),
  Cycle: 1,
  PayDay: 1,
  Method: "微信",
  W: (m.Water || 0) / 1000,
  P: (m.Power || 0) / 1000,
  Amount:
    x && "Lines" in x
      ? Math.abs(balance(x)) / 100
      : op === "退押金" && l
        ? deposit(l) / 100
        : op === "续签调租" && l
          ? l.Rent / 100
          : 0,
  Mode: "天数",
  Target: today.slice(0, 7) + "-01",
  Counts: "4,4,4",
  Inventory: l?.Inventory,
  Template: l?.Template || d.Settings.Templates?.split("---")[0],
  ...d.Settings,
});
type FieldKey = Exclude<keyof typeof v.value, "Override">;
type FieldType =
  | "text"
  | "number"
  | "date"
  | "area"
  | Array<string | [number | string, string]>;
const people = ref<Schema["TenantInput"][]>([{}]);
const fields: { key: FieldKey; label: string; type: FieldType }[] = [];
const add = (key: FieldKey, label: string, type: FieldType = "text") =>
  fields.push({ key, label, type });
if (["房源", "批量建房", "公摊", "费率", "复制楼层"].includes(op)) {
  add("Building", "楼栋名称");
  if (op === "房源") {
    add("Floor", "楼层");
    add("No", "房间号");
  }
  if (op === "复制楼层") {
    add("Source", "来源楼层");
    add("Floor", "新楼层");
  }
  if (op === "批量建房") {
    add("Floor", "起始楼层", "number");
    add("Counts", "各层房数，以逗号分隔");
  }
  if (["房源", "批量建房"].includes(op)) {
    add("Layout", "户型");
    add("Area", "面积 ㎡");
    add("Rent", "月租 ¥", "number");
  }
  if (op !== "复制楼层") {
    add("Water", "水价 ¥ / 吨");
    add("Power", "电价 ¥ / 度");
  }
}
if (op === "换房")
  add(
    "Room",
    "新房间",
    d.Rooms.filter((o) => !o.Archived && !active(o)).map((o) => [
      o.ID,
      addr(o.ID),
    ]),
  );
if (op === "公摊") {
  add("Target", "上次抄表日", "date");
  add("Mode", "分摊依据", ["天数", "用量"]);
}
if (
  reading ||
  op === "公摊" ||
  payment ||
  ["冲正", "续签调租", "杂费", "报修", "完工"].includes(op)
)
  add("Date", op === "续签调租" ? "生效日" : "业务日期", "date");
if (reading || op === "入住" || op === "公摊") {
  const t =
    op === "公摊" ? "总表期间用量" : op === "换表" ? "新表初值" : "累计读数";
  add("W", "水 · " + t, "number");
  add("P", "电 · " + t, "number");
}
if (op === "换表" || op === "换房") {
  add("OldWater", op === "换表" ? "旧水表末值" : "新房水表", "number");
  add("OldPower", op === "换表" ? "旧电表末值" : "新房电表", "number");
}
if (newLease) {
  add("PayDay", "后续收租日（1 至 31）", "number");
  if (op === "入住") add("Start", "入住日", "date");
  add("Cycle", "支付周期", [
    [1, "月付"],
    [3, "季付"],
    [6, "半年付"],
    [12, "年付"],
  ]);
  add("Rent", "月租 ¥", "number");
  add("Deposit", "已收押金 ¥", "number");
  add("Inventory", "家具与交接情况", "area");
}
if (newLease || op === "续签调租") {
  add("End", "到期日（不含）", "date");
  add("Template", "合同条款", "area");
}
if (op === "邀请") {
  add("Name", "成员账号");
  add("Role", "权限", ["经办", "只读"]);
}
if (payment || ["完工", "杂费", "续签调租"].includes(op))
  add("Amount", op === "续签调租" ? "新月租 ¥" : "金额 ¥", "number");
if (payment || newLease)
  add("Method", "支付渠道", ["微信", "支付宝", "现金", "银行转账", "其他"]);
if (
  [
    "杂费",
    "报修",
    "冲正",
    "退租",
    "换房",
    "退款",
    "减免",
    "押金抵扣",
    "退押金",
  ].includes(op)
)
  add("Note", op === "杂费" ? "收费项目" : "原因 / 备注", "area");
if (op === "设置") {
  add("Owner", "房东署名");
  add("Alerts", "提醒提前天数，如 30,15,7");
  add("Templates", "合同模板（用 --- 分隔）", "area");
}
const preview = ref<{ changes: Bill[]; p: Workspace; pending: Action }>(),
  file = ref<File>(),
  invite = ref("");

async function submit() {
  await guard(async () => {
    const f = v.value;
    if (op === "邀请") {
      invite.value = (
        await api("invite", { Name: f.Name, Role: f.Role })
      ).Invite;
      return;
    }
    if (preview.value) {
      await api("save", preview.value.pending);
      emit("done");
      return;
    }
    const Room = {
      ID: r.ID,
      Override: f.Override,
      Building: f.Building,
      Floor: String(f.Floor),
      No: f.No,
      Area: f.Area,
      Layout: f.Layout,
      Rent: fen(f.Rent),
      Water: f.Water,
      Power: f.Power,
    };
    const a: Action = {
      Key: crypto.randomUUID(),
      Revision: d.Revision,
      Op: op === "导入" || op === "批量建房" || op === "复制楼层" ? "批量" : op,
      ID: x?.ID || "",
      Date: f.Date,
      Note: f.Note,
      Method: f.Method,
      Mode: f.Mode,
      Room,
      Amount: fen(f.Amount),
      Target: f.Target,
      OldWater: qty(f.OldWater),
      OldPower: qty(f.OldPower),
      Meter: { Water: qty(f.W), Power: qty(f.P) },
      Lease: {
        Room: f.Room || r.ID,
        Start: op === "换房" ? f.Date : f.Start,
        End: f.End,
        Cycle: f.Cycle,
        PayDay: f.PayDay,
        Rent: fen(f.Rent),
        Deposit: fen(f.Deposit),
        Inventory: f.Inventory,
        Template: f.Template,
      },
      People: people.value,
      Settings: { Owner: f.Owner, Alerts: f.Alerts, Templates: f.Templates },
    };
    if (["费率", "公摊"].includes(op)) {
      a.ID = f.Building;
      if (!d.Rooms.some((o) => o.Building === a.ID)) throw Error("楼栋不存在");
    }
    if (a.Op === "批量") {
      const rows: Schema["ActionInput"][] = [];
      a.Rows = rows;
      if (op === "导入") {
        if (!file.value) throw Error("请选择文件");
        a.Rows = await imported(file.value);
      }
      if (op === "复制楼层")
        a.Rows = d.Rooms.filter(
          (o) => o.Building === f.Building && o.Floor === f.Source,
        ).map((o, i) => ({
          Op: "房源",
          Room: {
            ...o,
            ID: "",
            Floor: f.Floor,
            No: f.Floor + String(i + 1).padStart(2, "0"),
          },
        }));
      if (op === "批量建房")
        f.Counts.split(/[,，]/).forEach((n, i) => {
          if (!Number.isInteger(+n) || +n < 1 || +n > 99)
            throw Error("每层1至99间");
          for (let j = 1; j <= +n; j++) {
            let Floor = String(+f.Floor + i);
            rows.push({
              Op: "房源",
              Room: { ...Room, Floor, No: Floor + String(j).padStart(2, "0") },
            });
          }
        });
    }
    const pending: Action = JSON.parse(JSON.stringify(a));
    const p = await api("preview", pending);
    const changes = p.Bills.filter(
      (b, i) =>
        !d.Bills[i] ||
        sum(b.Lines) !== sum(d.Bills[i].Lines) ||
        balance(b, p) !== balance(d.Bills[i]),
    );
    preview.value = { changes, p, pending };
  });
}
</script>
<template>
  <div class="veil">
    <section class="panel">
      <header>
        <h2>{{ op }} {{ r.No || "" }}</h2>
        <button @click="emit('close')"><X /></button>
      </header>
      <div v-if="invite">
        <p>将邀请码私下交给 {{ v.Name }}，24 小时内有效</p>
        <code>{{ invite }}</code>
      </div>
      <form v-else-if="!preview" @submit.prevent="submit">
        <MeterAssist
          v-if="op === '抄表' && l"
          :lease="l.ID"
          :previous="m"
          @apply="(key, value) => (v[key] = value)"
        />
        <p v-if="fields.some((a) => a.key === 'Power')">
          单价可填固定金额或阶梯价，如 10:3,*:5（前 10 单位 3 元，超出部分 5
          元）。{{ op === "费率" ? "将更新全楼当前定价，已有账单不变。" : "" }}
        </p>
        <p v-if="reading">
          上期水表 {{ m.Water / 1000 }} · 电表 {{ m.Power / 1000 }}。{{
            op === "退租" ? "退租日不计租，结算后另行登记押金退补。" : ""
          }}
        </p>
        <p v-if="op === '公摊'">
          请先完成所有分表抄录。总表用量扣除期间分表后按比例分摊。
        </p>
        <p v-if="op === '出账' && l">
          生成 {{ next(l) }} 起的下一期租金，可提前收款。
        </p>
        <p v-if="op === '冲正' && x && 'Reverse' in x">
          原流水 {{ x.Kind }} {{ yuan(x.Amount) }}，将保留原记录并记入反向金额。
        </p>
        <template v-if="op === '入住'">
          <article v-for="(p, i) in people">
            <header>
              <b>{{ i ? "同住人" : "主租客" }}</b><button
                v-if="i"
                type="button"
                @click="people.splice(i, 1)"
              >
                <Trash2 />
              </button>
            </header>
            <select v-model="p.ID">
              <option :value="undefined">新建档案</option>
              <option v-for="t in d.Tenants" :value="t.ID">
                {{ t.Name }} · {{ t.Phone }}
              </option>
            </select>
            <div class="grid" v-if="!p.ID">
              <input v-model="p.Name" required placeholder="姓名" /><input
                v-model="p.Phone"
                placeholder="电话"
              /><input v-model="p.Card" placeholder="证件号码（选填）" /><input
                v-model="p.Note"
                placeholder="紧急联系人 / 车牌 / 备注"
              />
            </div>
          </article>
          <button type="button" @click="people.push({})">
            <Plus />添加同住人
          </button></template
        >
        <div v-if="op === '导入'">
          <p>
            使用模板，每行一间房。日期为 YYYY-MM-DD
            文本，入住日作为本系统首期起点，期初欠款另计。
          </p>
          <input
            type="file"
            accept=".xlsx"
            @change="file = ($event.target as HTMLInputElement).files?.[0]"
          />
        </div>
        <label v-if="op === '房源'"
          ><input type="checkbox" style="width: auto" v-model="v.Override" />
          独立定价（全楼更新时保留）</label
        >
        <div class="grid">
          <label v-for="f in fields" :class="{ wide: f.type === 'area' }"
            >{{ f.label }}
            <select v-if="Array.isArray(f.type)" v-model="v[f.key]" required>
              <option
                v-for="o in f.type"
                :value="typeof o === 'string' ? o : o[0]"
              >
                {{ typeof o === "string" ? o : o[1] }}
              </option>
            </select>
            <template v-else-if="f.type === 'area'"
              ><select
                v-if="f.key === 'Template' && d.Settings.Templates"
                v-model="v.Template"
              >
                <option v-for="t in d.Settings.Templates.split('---')">
                  {{ t }}
                </option></select
              ><textarea v-model="v[f.key]" rows="4" />
            </template>
            <input
              v-else
              v-model="v[f.key]"
              :type="f.type"
              :step="
                ['W', 'P', 'OldWater', 'OldPower'].includes(f.key)
                  ? 0.001
                  : 0.01
              "
              :min="f.type === 'number' ? 0 : undefined"
              :required="
                !['Area', 'Layout', 'Alerts', 'Owner'].includes(f.key)
              "
          /></label>
        </div>
        <footer>
          <button class="primary" :disabled="busy">
            {{ op === "邀请" ? "生成邀请码" : "预览并核对" }}
          </button>
        </footer>
      </form>
      <div v-else>
        <h3>确认{{ op }}</h3>
        <p v-if="reading">本次水表 {{ v.W }}，电表 {{ v.P }}</p>
        <p v-if="newLease">
          {{ preview.pending.Lease?.Start }} 至 {{ v.End }} · 每
          {{ v.Cycle }} 个月付 · 月租
          {{ yuan(preview.pending.Lease?.Rent ?? 0) }}
        </p>
        <p v-if="op === '费率'">
          {{ v.Building }}　水价 {{ v.Water }} · 电价 {{ v.Power }}
        </p>
        <p v-if="preview.pending.Rows">
          共 {{ preview.pending.Rows.length }} 项操作
        </p>
        <p v-else-if="op === '房源'">
          {{ v.Building }} · {{ v.Floor }} 层 · {{ v.No }} ·
          {{ yuan(preview.pending.Room?.Rent ?? 0) }} / 月
        </p>
        <p v-else>
          {{ v.Date }}
          {{ preview.pending.Amount ? yuan(preview.pending.Amount) : "" }}
          {{ v.Note }}
        </p>
        <article v-for="b in preview.changes">
          {{
            preview.p.Rooms.find(
              (r) =>
                r.ID === preview?.p.Leases.find((o) => o.ID === b.Lease)?.Room,
            )?.No
          }}
          · {{ b.Kind }} {{ b.From }}
          <p v-for="line in b.Lines">
            {{ line.Name }}　{{ yuan(line.Amount) }}
          </p>
          <b>待结 {{ yuan(balance(b, preview.p)) }}</b>
        </article>
        <p v-if="newLease">
          登记已收押金 {{ yuan(preview.pending.Lease?.Deposit ?? 0) }}
        </p>
        <footer>
          <button @click="preview = undefined">返回修改</button
          ><button class="primary" @click="submit" :disabled="busy">
            确认保存
          </button>
        </footer>
      </div>
    </section>
  </div>
</template>
