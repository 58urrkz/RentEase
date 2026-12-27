import type { components, paths } from "./platform";

export type Schema = components["schemas"];
export type Room = Schema["Room"];
export type Tenant = Schema["Tenant"];
export type Lease = Schema["Lease"];
export type Bill = Schema["Bill"];
export type Repair = Schema["Repair"];
export type Entry = Schema["Entry"];
export type Action = Schema["Action"];
export type EditorItem = Room | Lease | Bill | Entry | Repair;
export type EditorOp = Action["Op"] | "邀请" | "导入" | "复制楼层" | "批量建房";
export type DetailRecords = {
  房间详情: Room;
  租客档案: Tenant;
  租约详情: Lease;
  账单详情: Bill;
  流水详情: Entry;
  维修记录: Repair;
  抄表凭证: Schema["Meter"];
};
export type Detail = DetailRecords[keyof DetailRecords];

type JsonBody<T> = T extends {
  requestBody: { content: { "application/json": infer Body } };
}
  ? Body
  : never;
export type Route = {
  [P in keyof paths]: P extends `/api/v2/${infer Name}`
    ? paths[P] extends { post: object }
      ? Name
      : never
    : never;
}[keyof paths];
type Post<P extends Route> = paths[`/api/v2/${P}`]["post"];
export type Body<P extends Route> = JsonBody<Post<P>>;
export type Result<P extends Route> =
  Post<P>["responses"][200]["content"] extends {
    "application/json": infer Data;
  }
    ? Data
    : never;
export type AdminRoute =
  Extract<Route, `admin/${string}`> extends `admin/${infer Path}`
    ? Exclude<Path, "reconcile" | "statement">
    : never;
export type AdminRequest = <P extends AdminRoute>(
  path: P,
  params: Body<`admin/${P}`>,
) => Promise<void>;
