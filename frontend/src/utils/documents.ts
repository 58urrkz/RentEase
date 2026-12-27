import type { Schema } from "../types/ledger";
import { fen, qty } from "./ledger";
export function saveFile(blob: Blob, name: string) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 3000);
}
export async function sheet(name: string, rows: (string | number)[][]) {
  const Excel = await import("exceljs");
  const wb = new Excel.Workbook(),
    s = wb.addWorksheet(name);
  s.addRows(rows);
  if (name === "导入模板") {
    const history = wb.addWorksheet("历史账单");
    history.addRow(["楼栋", "房号", "日期", "收费项目", "应收", "已收"]);
    history.columns.forEach((c) => (c.width = 18));
  }
  s.columns.forEach((c) => (c.width = 22));
  s.getRow(1).font = { bold: true, color: { argb: "FF0071E3" } };
  saveFile(new Blob([await wb.xlsx.writeBuffer()]), name + ".xlsx");
}
export const headers = [
  "楼栋",
  "楼层",
  "房号",
  "月租",
  "面积",
  "户型",
  "水价",
  "电价",
  "租客",
  "电话",
  "入住日",
  "到期日",
  "实收押金",
  "水表",
  "电表",
  "期初欠款",
];
export async function imported(file: File) {
  const Excel = await import("exceljs"),
    wb = new Excel.Workbook();
  await wb.xlsx.load(await file.arrayBuffer());
  const rows: Schema["ActionInput"][] = [];
  if (
    !wb.worksheets[0] ||
    headers.some((v, i) => wb.worksheets[0].getRow(1).getCell(i + 1).text !== v)
  )
    throw Error("请使用房源导入模板");
  wb.worksheets[0].eachRow((row, i) => {
    if (i === 1) return;
    const [
      Building,
      Floor,
      No,
      rent,
      Area,
      Layout,
      Water,
      Power,
      Name,
      Phone,
      Start,
      End,
      dep,
      w,
      p,
      debt,
    ] = headers.map((_, j) => row.getCell(j + 1).text.trim());
    const Room = {
      Building,
      Floor,
      No,
      Rent: fen(rent),
      Area,
      Layout,
      Water: Water || "3",
      Power: Power || "0.6",
    };
    let openingDebt: number;
    try {
      openingDebt = fen(debt);
    } catch {
      throw Error("第 " + i + " 行期初欠款无效，请填写非负金额，最多两位小数");
    }
    if (!Name && openingDebt)
      throw Error("第 " + i + " 行有期初欠款，请补充租客和租约");
    rows.push({ Op: "房源", Room });
    if (Name) {
      rows.push({
        Op: "入住",
        Room,
        Lease: { Start, End, Rent: Room.Rent, Deposit: fen(dep), Cycle: 1 },
        People: [{ Name, Phone }],
        Meter: { Water: qty(w), Power: qty(p) },
        Method: "历史导入",
      });
      if (openingDebt > 0)
        rows.push({
          Op: "杂费",
          Room,
          Amount: openingDebt,
          Note: "期初欠款",
          Date: Start,
        });
    }
  });
  wb.getWorksheet("历史账单")?.eachRow((row, i) => {
    if (i === 1) return;
    const [Building, No, Date, Note, amount, paid] = [1, 2, 3, 4, 5, 6].map(
      (k) => row.getCell(k).text.trim(),
    );
    rows.push({
      Op: "历史账单",
      Room: { Building, No },
      Note,
      Date,
      Amount: fen(amount),
      Lines: [{ Amount: fen(paid) }],
    });
  });
  return rows;
}
export async function word(text: string) {
  const { Document, Paragraph, Packer } = await import("docx");
  saveFile(
    await Packer.toBlob(
      new Document({
        sections: [
          { children: text.split("\n").map((text) => new Paragraph(text)) },
        ],
      }),
    ),
    "租赁合同.docx",
  );
}
export async function picture(el: HTMLElement) {
  const canvas = await (await import("html2canvas")).default(el, { scale: 2 });
  const image = await new Promise<Blob>((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(Error("无法生成账单图片")))),
  );
  saveFile(image, "账单.png");
}
