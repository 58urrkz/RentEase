import type { Schema } from "../types/ledger";

export type StatementLine = Schema["StatementLine"];
export const statementHeader = "日期,订单号,类型,金额分";
const lineKey = (row: StatementLine) => row.Order + "/" + row.Kind;
export type Difference = {
  Order: string;
  Kind: string;
  Local?: number;
  File?: number;
  Issue: "仅平台有" | "仅文件有" | "金额不符";
};

// Fixed four-column interchange. Reject extra fields (including personal data)
// and ambiguous values instead of attempting to coerce an unknown bank format.
export function parseStatement(text: string, day: string): StatementLine[] {
  const lines = text.replace(/^\uFEFF/, "").split(/\r?\n/);
  if (lines.at(-1) === "") lines.pop();
  if (lines.shift() !== statementHeader)
    throw new Error("表头不匹配，请下载空白模板并按模板整理。");
  if (lines.length > 10000) throw new Error("单日最多比对 10000 条流水。");
  const keys = new Map<string, number>();
  return lines.map((line, i) => {
    const row = "第 " + (i + 2) + " 行";
    const fields = line.split(",").map((s) => s.replace(/^"([^"]*)"$/, "$1"));
    if (fields.length !== 4) throw new Error(row + "应有四列。");
    const [date, order, Kind, amount] = fields;
    if (date !== day) throw new Error(row + "日期与所选对账日不符。");
    if (!/^[a-fA-F0-9]{32}$/.test(order))
      throw new Error(row + "请填写完整的 32 位平台订单号。");
    if (Kind !== "支付" && Kind !== "退款")
      throw new Error(row + "类型应为支付或退款。");
    const Amount = Number(amount);
    if (
      !/^-?[1-9]\d*$/.test(amount) ||
      Math.abs(Amount) > 2147483647 ||
      Amount > 0 !== (Kind === "支付")
    )
      throw new Error(row + "金额请用整数分，支付为正，退款为负。");
    const item = { Order: order.toLowerCase(), Kind, Amount };
    const key = lineKey(item);
    const prior = keys.get(key);
    if (prior) throw new Error(row + "与第 " + prior + " 行订单号和类型重复。");
    keys.set(key, i + 2);
    return item;
  });
}

export function compareStatements(
  platform: StatementLine[],
  file: StatementLine[],
) {
  const remaining = new Map(file.map((line) => [lineKey(line), line]));
  if (
    remaining.size !== file.length ||
    new Set(platform.map(lineKey)).size !== platform.length
  )
    throw new Error("同一订单存在重复类型的流水，请先核查。");
  const differences: Difference[] = [];
  let matched = 0;
  for (const line of platform) {
    const { Order, Kind, Amount: Local } = line;
    const key = lineKey(line);
    const other = remaining.get(key);
    if (!other) differences.push({ Order, Kind, Local, Issue: "仅平台有" });
    else if (other.Amount !== Local)
      differences.push({
        Order,
        Kind,
        Local,
        File: other.Amount,
        Issue: "金额不符",
      });
    else matched++;
    remaining.delete(key);
  }
  for (const { Order, Kind, Amount: File } of remaining.values())
    differences.push({ Order, Kind, File, Issue: "仅文件有" });
  const net = (rows: StatementLine[]) =>
    rows.reduce((n, row) => n + row.Amount, 0);
  return {
    matched,
    differences,
    platformNet: net(platform),
    fileNet: net(file),
  };
}

export function statementCSV(day: string, lines: StatementLine[]) {
  return (
    [
      statementHeader,
      ...lines.map((line) =>
        [day, line.Order, line.Kind, line.Amount].join(","),
      ),
    ].join("\r\n") + "\r\n"
  );
}

export function differencesCSV(day: string, lines: Difference[]) {
  return (
    [
      "日期,订单号,类型,平台金额分,文件金额分,差异原因",
      ...lines.map((line) =>
        [day, line.Order, line.Kind, line.Local, line.File, line.Issue].join(
          ",",
        ),
      ),
    ].join("\r\n") + "\r\n"
  );
}
