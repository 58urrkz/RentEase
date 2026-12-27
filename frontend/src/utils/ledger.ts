import type { Room, Lease, Bill, Entry } from "../types/ledger";
import { db } from "../stores/session";
type Numeric = string | number | undefined;
export const today = new Date(
  Date.now() - new Date().getTimezoneOffset() * 60000,
)
  .toISOString()
  .slice(0, 10);
export const yuan = (n: number) =>
  "¥" + ((n || 0) / 100).toLocaleString("zh-CN", { maximumFractionDigits: 2 });
function scaled(n: Numeric, k: number) {
  if (
    typeof n === "string" &&
    n.trim() &&
    !/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(n.trim())
  )
    throw Error("金额或读数请填写非负十进制数");
  const x = Number(n ?? 0) * k;
  if (
    !Number.isSafeInteger(Math.round(x)) ||
    x < 0 ||
    Math.abs(x - Math.round(x)) > 0.00001
  )
    throw Error("金额或读数的格式不正确");
  return Math.round(x);
}
export const fen = (n: Numeric) => scaled(n, 100),
  qty = (n: Numeric) => scaled(n, 1000);
export function sum(items: readonly { Amount: number }[] | null): number;
export function sum<T>(
  items: readonly T[] | null,
  get: (item: T) => number,
): number;
export function sum<T>(items: readonly T[] | null, get?: (item: T) => number) {
  let total = 0;
  for (const item of items ?? []) {
    if (get) total += get(item);
    else if (
      typeof item === "object" &&
      item &&
      "Amount" in item &&
      typeof item.Amount === "number"
    )
      total += item.Amount;
    else throw Error("账本缺少金额");
  }
  return total;
}
export const room = (id: string) => db.value.Rooms.find((r) => r.ID === id);
export function lease(id: string) {
  const found = db.value.Leases.find((l) => l.ID === id);
  if (!found) throw Error("租约不存在，请刷新账本");
  return found;
}
export const person = (id: string) => db.value.Tenants.find((p) => p.ID === id);
export const active = (r: Pick<Room, "ID"> | undefined) =>
  db.value.Leases?.find((l) => l.Room === r?.ID && !l.Closed);
export const names = (l?: Lease) =>
  l?.People?.map((id) => person(id)?.Name).join("、") || "空置";
export const addr = (id: string) => room(id)?.Building + " · " + room(id)?.No;
export const balance = (b: Bill, d: { Entries: Entry[] } = db.value) =>
  sum(b.Lines) - sum(d.Entries.filter((e) => e.Bill === b.ID));
export const deposit = (l: Lease) =>
  sum(
    db.value.Entries.filter((e) => e.Lease === l.ID),
    (e) => (!e.Bill ? e.Amount : e.Kind === "押金抵扣" ? -e.Amount : 0),
  );
export const due = (l?: Lease) =>
  l
    ? sum(
        db.value.Bills.filter((b) => b.Lease === l.ID),
        (b) => Math.max(0, balance(b)),
      )
    : 0;
export const last = (id?: string) =>
  db.value.Meters?.filter((m) => m.Room === id).at(-1) ?? {
    Water: 0,
    Power: 0,
  };
export const next = (l: Lease) =>
  db.value.Bills.filter((b) => b.Lease === l.ID && b.Kind === "房租")
    .map((b) => b.To)
    .sort()
    .at(-1) || l.Start;
