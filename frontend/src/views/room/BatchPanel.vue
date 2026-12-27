<script setup lang="ts">
import { ref, computed } from "vue";
import { ElMessage } from "element-plus";
import {
  db,
  write,
  admin,
  busy,
  guard,
  api,
  active,
  last,
  next,
  addr,
  today,
  fen,
  qty,
  sum,
  yuan,
} from "../../data";
import { visible } from "../../stores/workspace";

import type { Room, Action } from "../../types/ledger";
type Mode = "抄表" | "出账" | "调挂牌租金" | "归档" | "恢复";
type Row = { room: Room; selected: boolean; water: string; power: string };
type Review = { request: Action; details: string[]; total: number };
const opened = ref(false),
  mode = ref<Mode>("抄表"),
  date = ref(today),
  rent = ref("");
const rows = ref<Row[]>([]),
  review = ref<Review>();
const choices = computed<Mode[]>(() =>
  admin.value
    ? ["抄表", "出账", "调挂牌租金", "归档", "恢复"]
    : ["抄表", "出账"],
);
const chosen = computed(() => rows.value.filter((r) => r.selected));
const single = computed(() => ["归档", "恢复"].includes(mode.value));
function start(op: Mode) {
  mode.value = op;
  review.value = undefined;
  const rooms: Room[] =
    op === "恢复"
      ? db.value.Rooms.filter((r: Room) => r.Archived)
      : visible.value;
  rows.value = rooms
    .filter((r) => {
      const l = active(r);
      if (op === "抄表") return !!l;
      if (op === "出账") return l && next(l) < l.End;
      return op !== "归档" || !l;
    })
    .map((room) => ({ room, selected: false, water: "", power: "" }));
  opened.value = true;
}
function nextBilling(room: Room) {
  const current = active(room);
  return current ? next(current) : "无在租合同";
}
function preview() {
  guard(async () => {
    const items = chosen.value,
      op = mode.value;
    if (!items.length || (single.value && items.length !== 1))
      throw Error("请检查所选房间");
    const base = { Key: crypto.randomUUID(), Revision: db.value.Revision };
    const request: Action =
      op === "归档" || op === "恢复"
        ? { ...base, Op: op, ID: items[0].room.ID }
        : {
            ...base,
            Op: "批量处理",
            Rows: items.map(({ room, water, power }) => {
              if (op === "调挂牌租金") {
                if (!rent.value.trim()) throw Error("请填写挂牌租金");
                return { Op: "房源", Room: { ...room, Rent: fen(rent.value) } };
              }
              const ID = active(room)?.ID;
              if (!ID) throw Error("该房间没有在租合同，请刷新");
              if (op === "出账") return { Op: op, ID };
              if (!water.trim() || !power.trim())
                throw Error(addr(room.ID) + " 请填写水电读数");
              return {
                Op: op,
                ID,
                Date: date.value,
                Meter: { Water: qty(water), Power: qty(power) },
              };
            }),
          };
    const result = await api("preview", request);
    const bills = result.Bills.slice(db.value.Bills.length);
    const details = items.map(({ room, water, power }) => {
      const label = addr(room.ID) + " · ";
      if (single.value) return label + op;
      if (op === "调挂牌租金")
        return label + yuan(room.Rent) + " → " + yuan(fen(rent.value));
      const lines = bills
        .filter((b) => b.Lease === active(room)?.ID)
        .map(
          (b) =>
            b.From + " 至 " + b.To + " " + b.Kind + " " + yuan(sum(b.Lines)),
        );
      return (
        label +
        (op === "抄表"
          ? date.value + " 水 " + water + " 电 " + power + " · "
          : "") +
        (lines.join("，") || "无新增费用")
      );
    });
    review.value = { request, details, total: sum(bills, (b) => sum(b.Lines)) };
  });
}
function submit() {
  guard(async () => {
    if (!review.value) throw Error("请先预览");
    await api("save", review.value.request);
    opened.value = false;
    ElMessage.success("已保存");
  });
}
</script>
<template>
  <button v-if="write" @click="start('抄表')">
    {{ admin ? "批量操作与归档" : "批量操作" }}
  </button>
  <Teleport to="body">
    <div v-if="opened" class="veil" @click.self="!busy && (opened = false)">
      <section
        class="panel batch"
        role="dialog"
        aria-modal="true"
        aria-label="批量操作"
      >
        <header>
          <h3>{{ review ? "确认" + mode : "批量操作" }}</h3>
          <button :disabled="busy" @click="opened = false">关闭</button>
        </header>
        <fieldset :disabled="busy" v-if="!review">
          <div class="actions">
            <button
              v-for="op in choices"
              :class="{ on: op === mode }"
              @click="start(op)"
            >
              {{ op }}
            </button>
          </div>
          <p>
            {{ mode === "恢复" ? "全部归档房源" : "当前筛选范围" }} ·
            {{ rows.length }} 间可选
          </p>
          <label v-if="mode === '抄表'"
            >抄表日期<input type="date" v-model="date"
          /></label>
          <label v-if="mode === '调挂牌租金'"
            >新月租（元），现有合同不变<input
              inputmode="decimal"
              v-model="rent"
          /></label>
          <p v-if="mode === '归档'">
            每次归档一间空房，保留历史流水。请先结清账单、押金并完成维修。
          </p>
          <button
            v-if="rows.length && !single"
            @click="rows.forEach((r) => (r.selected = true))"
          >
            全选
          </button>
          <button
            v-if="chosen.length"
            @click="rows.forEach((r) => (r.selected = false))"
          >
            清空
          </button>
          <div v-for="r in rows" :key="r.room.ID" class="entry">
            <label
              ><input
                type="checkbox"
                :checked="r.selected"
                @change="
                  r.selected = !r.selected;
                  if (single)
                    rows.forEach((x) => {
                      if (x !== r) x.selected = false;
                    });
                "
              />{{ addr(r.room.ID) }}</label
            >
            <small v-if="mode === '出账'"
              >下一期从 {{ nextBilling(r.room) }} 开始</small
            >
            <template v-if="mode === '抄表'">
              <small
                >上次水 {{ last(r.room.ID).Water / 1000 }} · 电
                {{ last(r.room.ID).Power / 1000 }}</small
              >
              <div class="meters">
                <input
                  aria-label="水表"
                  placeholder="本次水表"
                  inputmode="decimal"
                  v-model="r.water"
                  @input="r.selected = true"
                />
                <input
                  aria-label="电表"
                  placeholder="本次电表"
                  inputmode="decimal"
                  v-model="r.power"
                  @input="r.selected = true"
                />
              </div>
            </template>
          </div>
          <button
            class="primary"
            :disabled="!chosen.length || chosen.length > 500"
            @click="preview"
          >
            预览 {{ chosen.length }} 间
          </button>
        </fieldset>
        <template v-else>
          <p v-for="line in review.details">{{ line }}</p>
          <h3 v-if="mode === '抄表' || mode === '出账'">
            新增应收 {{ yuan(review.total) }}
          </h3>
          <button :disabled="busy" @click="review = undefined">返回修改</button>
          <button class="primary" :disabled="busy" @click="submit">
            确认提交
          </button>
        </template>
      </section>
    </div>
  </Teleport>
</template>
<style scoped>
.batch fieldset {
  min-width: 0;
  border: 0;
  padding: 0;
  margin: 0;
}
.batch .actions {
  flex-wrap: wrap;
}
.entry {
  padding: 12px 0;
  border-bottom: 1px solid #8883;
}
.entry label {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-wrap: anywhere;
}
.entry input[type="checkbox"] {
  width: 18px;
  height: 18px;
}
.meters {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  margin-top: 8px;
}
.meters input {
  min-width: 0;
  width: 100%;
}
.batch .primary {
  margin-top: 16px;
}
</style>
