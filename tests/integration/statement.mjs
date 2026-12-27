import assert from "node:assert/strict";
import {
  compareStatements,
  differencesCSV,
  parseStatement,
  statementCSV,
  statementHeader,
} from "../../frontend/src/utils/statement.ts";

const day = "2025-02-02";
const a = "a".repeat(32),
  b = "b".repeat(32),
  c = "c".repeat(32);
const payment = { Order: a, Kind: "支付", Amount: 100 };
const refund = { Order: a, Kind: "退款", Amount: -100 };
const local = [payment, refund, { ...payment, Order: b }];
const parse = (str) => parseStatement(str, day);
const csv = statementCSV(day, local);
assert.deepEqual(parse("\uFEFF" + csv), local);
assert.deepEqual(parse(csv.trim().replaceAll("\r", "")), local);
assert.deepEqual(parse(csv.replace(a, '"' + a.toUpperCase() + '"')), local);
assert.deepEqual(parse(statementHeader), []);
assert.deepEqual(compareStatements(local, local.slice().reverse()), {
  matched: 3,
  differences: [],
  platformNet: 100,
  fileNet: 100,
});
const wrong = [
  { ...payment, Amount: 99 },
  { ...refund, Amount: -99 },
  { ...payment, Order: c },
];
const result = compareStatements(local, parse(statementCSV(day, wrong)));
assert.equal(result.platformNet, result.fileNet);
assert.equal(result.matched, 0);
assert.deepEqual(
  result.differences.map((x) => x.Issue),
  ["金额不符", "金额不符", "仅平台有", "仅文件有"],
);
const details = differencesCSV(day, result.differences);
assert(details.includes(b + ",支付,100,,仅平台有"));
assert(details.includes(c + ",支付,,100,仅文件有"));
assert.throws(() => parse(csv.replace(b, a.toUpperCase())), /重复/);
assert.throws(() => compareStatements([payment, payment], []), /重复/);
assert.throws(() => parse(csv.replace(day, "2025-02-01")), /日期/);
assert.throws(() => parse(csv.replace("订单号", "卡号")), /表头/);
assert.throws(() => parse(csv.replace(a, "=1+2")), /订单号/);
assert.throws(() => parse(csv.replace("退款", "退单")), /类型/);
assert.throws(() => parse(csv.replace(a, a + ",多余列")), /四列/);
for (const amount of [
  "-10",
  "0",
  "00",
  "1.2",
  "1e2",
  " ",
  "2147483648",
  "=100",
]) {
  assert.throws(() => parse(csv.replace(",100", "," + amount)), /整数分/);
}
assert.throws(() => parse(csv.replace("-100", "100")), /整数分/);
assert.throws(() => parse(statementHeader + "\n".repeat(10002)), /10000/);
console.log(
  "Statement format, signed amounts, missing rows, equal net discrepancies and duplicate checks passed.",
);
