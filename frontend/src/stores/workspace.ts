import type {
  Room,
  Lease,
  Bill,
  Repair,
  Detail,
  DetailRecords,
  EditorItem,
  EditorOp,
  Body,
} from "../types/ledger";
import type { Page } from "../types/navigation";
type Task =
  | { t: string; repair: Repair; l?: never }
  | { t: string; l: Lease; repair?: never };
export const blankCredentials = (): Body<"login"> & Body<"register"> => ({
  Name: "",
  Password: "",
  Organization: "",
  Channel: "",
});
import { ref, computed, watchEffect } from "vue";
import { page } from "../router";
import { ElMessage } from "element-plus";
import {
  db as d,
  admin,
  write,
  api,
  guard,
  busy,
  today,
  room,
  lease,
  person,
  active,
  addr,
  names,
  balance,
  deposit,
  due,
  next,
  yuan,
  sum,
  sheet,
  headers,
  saveFile,
  picture,
  word,
} from "../data";
export const building = ref(""),
  view = ref(localStorage.view === "表格" ? "表格" : "卡片"),
  theme = ref(localStorage.theme || "自动"),
  search = ref(""),
  status = ref("全部"),
  month = ref(today.slice(0, 7)),
  menu = ref(false);
export const credentials = ref(blankCredentials()),
  activate = ref(false),
  loaded = ref(false),
  edit = ref<EditorOp | "">(""),
  item = ref<EditorItem>(),
  detail = ref<Detail>(),
  kind = ref(""),
  doc = ref(""),
  docType = ref(""),
  paper = ref<HTMLElement>(),
  filter = ref("待收"),
  focusLease = ref(""),
  version = ref(0);
watchEffect(() => {
  localStorage.view = view.value;
  localStorage.theme = document.documentElement.dataset.theme = theme.value;
});
export const buildings = computed<string[]>(() => [
  ...new Set<string>(d.value.Rooms.map((r) => r.Building)),
]);
export const all = computed(() =>
  d.value.Rooms.filter(
    (r) => !r.Archived && (!building.value || r.Building === building.value),
  ),
);
export const occupied = computed(() => all.value.filter(active));
export const repair = (r: Room) =>
  d.value.Repairs.find((a) => a.Room === r.ID && !a.Done);
export const match = (...args: unknown[]) =>
  args.join(" ").toLowerCase().includes(search.value.trim().toLowerCase());
export const days = (l: Lease) =>
  Math.round((Date.parse(l.End) - Date.parse(today)) / 86400000);
export const alerts = computed(() =>
  (d.value.Settings.Alerts || "30,15,7")
    .split(/[,，]/)
    .map(Number)
    .sort((a, b) => a - b),
);
export const soon = (l?: Lease) =>
  l && !l.Closed && days(l) <= (alerts.value.at(-1) ?? 0);
export const tasks = computed(() =>
  d.value.Repairs.filter((r) => !r.Done)
    .map<Task>((r) => ({ repair: r, t: "待维修" }))
    .concat(
      d.value.Leases.flatMap((l) => {
        const a: Task[] = [];
        if (soon(l))
          a.push({
            l,
            t:
              days(l) <= 0
                ? "合同到期"
                : "合同剩余 " +
                  days(l) +
                  " 天 · " +
                  alerts.value.find((t) => t >= days(l)) +
                  " 天提醒",
          });
        if (!l.Closed && next(l) <= today && next(l) < l.End)
          a.push({ l, t: "待出账 " + next(l) });
        const late = sum(
          d.value.Bills.filter((b) => b.Lease === l.ID && b.Date <= today),
          (b) => Math.max(0, balance(b)),
        );
        if (late) a.push({ l, t: "到期未收 " + yuan(late) });
        return a;
      }),
    ),
);
export const visible = computed(() =>
  all.value.filter((r) => {
    const l = active(r);
    return (
      match(addr(r.ID), names(l)) &&
      {
        全部: true,
        在租: !!l,
        空置: !l,
        待收: due(l) > 0,
        维修: !!repair(r),
        临期: soon(l),
      }[status.value]
    );
  }),
);
export const floors = computed(() => {
  const groups = new Map<string, Room[]>();
  for (const r of [...visible.value].sort(
    (a, b) =>
      a.Building.localeCompare(b.Building) ||
      b.Floor.localeCompare(a.Floor, "zh", { numeric: true }) ||
      a.No.localeCompare(b.No, "zh", { numeric: true }),
  )) {
    const k = r.Building + "  /  " + r.Floor + " 层";
    const group = groups.get(k) ?? [];
    group.push(r);
    groups.set(k, group);
  }
  return [...groups];
});
export const amount = computed(() =>
  sum(
    d.value.Leases.filter((l) => all.value.some((r) => r.ID === l.Room)),
    due,
  ),
);
export const bills = computed(() =>
  d.value.Bills.filter(
    (b) =>
      (!focusLease.value || b.Lease === focusLease.value) &&
      match(
        addr(lease(b.Lease).Room),
        names(lease(b.Lease)),
        b.Kind,
        b.Note,
        b.Date,
      ) &&
      {
        待收: balance(b) > 0,
        逾期: balance(b) > 0 && b.Date < today,
        已结清: !balance(b),
        待退: balance(b) < 0,
        全部: true,
      }[filter.value],
  ).reverse(),
);
export const entries = computed(() =>
  d.value.Entries.filter((e) => e.Date.startsWith(month.value)),
);
export const costs = computed(() =>
  d.value.Repairs.filter((e) => e.Done && e.Date.startsWith(month.value)),
);
export const cash = computed(() =>
  sum(entries.value.filter((e) => ["收款", "退款"].includes(e.Kind))),
);
export const selected = computed(() => detail.value);
export function go(n: Page) {
  page.value = n;
  kind.value = "";
  menu.value = false;
  search.value = "";
  focusLease.value = "";
  window.scrollTo(0, 0);
}
export function show(k: "管理房源" | "待办提醒"): void;
export function show<K extends keyof DetailRecords>(
  k: K,
  x: DetailRecords[NoInfer<K>] | undefined,
): void;
export function show(k: string, x?: Detail) {
  if (!x && k !== "管理房源" && k !== "待办提醒") {
    ElMessage.warning("找不到记录，请刷新账本");
    return;
  }
  kind.value = k;
  detail.value = x;
  version.value =
    x && "Versions" in x ? Math.max(0, (x.Versions?.length ?? 0) - 1) : 0;
}
export function open(op: EditorOp, x?: EditorItem) {
  edit.value = op;
  item.value = x;
}
export function done() {
  edit.value = "";
  kind.value = "";
  ElMessage.success("已保存");
}
export function byLease(l: Lease) {
  go("账单");
  filter.value = "全部";
  focusLease.value = l.ID;
}
export function login(register = false) {
  guard(async () => {
    await api(register ? "register" : "login", credentials.value);
    if (location.pathname === "/landlord")
      history.replaceState(null, "", "/landlord");
    activate.value = false;
    doc.value = kind.value = edit.value = building.value = "";
    detail.value = item.value = undefined;
    go("房源");
    credentials.value = blankCredentials();
  });
}
export function logout() {
  guard(async () => {
    await api("logout");
    location.reload();
  });
}
export function exportBills() {
  guard(() =>
    sheet("账单", [
      ["房屋", "租客", "项目", "日期", "应收", "待结"],
      ...bills.value.map((b) => [
        addr(lease(b.Lease).Room),
        names(lease(b.Lease)),
        b.Kind,
        b.Date,
        sum(b.Lines) / 100,
        balance(b) / 100,
      ]),
    ]),
  );
}
export async function attach(e: Event) {
  const input = e.target;
  if (!(input instanceof HTMLInputElement)) return;
  const f = input.files?.[0],
    target = selected.value;
  if (!f || !target) return;
  await guard(async () => {
    await api(`upload?id=${target.ID}&name=${encodeURIComponent(f.name)}`, f);
    ElMessage.success("上传完成");
  });
  input.value = "";
}
export function printDoc(t: string, lines: string[]) {
  docType.value = t;
  doc.value = [t, "", ...lines].join("\n");
}
export function contract(l: Lease) {
  const v = l.Versions?.[version.value];
  if (!v) {
    ElMessage.warning("当前租约没有可预览的合同版本");
    return;
  }
  printDoc("房屋租赁合同", [
    "出租方：" + (d.value.Settings.Owner || "____________"),
    "承租方：" + names(l),
    "房源：" + addr(l.Room),
    "期限：" + v.From + " 至 " + v.End + "（不含）",
    "月租：" + yuan(v.Rent) + "　每 " + l.Cycle + " 个月付",
    "收租日：首期入住日，之后每期首月 " + (l.PayDay || 1) + " 日，遇短月取月末",
    "押金：" + yuan(l.Deposit),
    "交接：" + l.Inventory,
    "",
    v.Template,
    "",
    "出租方签字：                 承租方签字：",
  ]);
}
export function receipt(b: Bill) {
  printDoc("费用账单", [
    addr(lease(b.Lease).Room),
    b.From + " 至 " + b.To,
    "",
    ...(b.Lines ?? []).map((a) => a.Name + "　" + yuan(a.Amount)),
    "",
    "合计　" + yuan(sum(b.Lines)),
    "待结　" + yuan(balance(b)),
  ]);
}
export function statement(l: Lease) {
  printDoc("退租结算单", [
    addr(l.Room) + "　" + names(l),
    l.Start + " 至 " + l.Closed,
    l.Note,
    ...d.value.Bills.filter((b) => b.Lease === l.ID).map(
      (b) => b.Date + " " + b.Kind + " 待结 " + yuan(balance(b)),
    ),
    "剩余押金 " + yuan(deposit(l)),
    "应收净额（负数为应退） " +
      yuan(
        sum(
          d.value.Bills.filter((b) => b.Lease === l.ID),
          (b) => balance(b),
        ) - deposit(l),
      ),
  ]);
}
export const alert = window.alert,
  print = () => window.print();
export const ask = (msg: string, fn: () => Promise<unknown>) => {
  if (window.confirm(msg)) guard(fn);
};
