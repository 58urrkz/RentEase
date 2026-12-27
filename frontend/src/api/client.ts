import { ElMessage } from "element-plus";
import {
  db,
  busy,
  normalize,
  emptySession,
  type Workspace,
  type WorkspaceResponse,
} from "../stores/session";
import type { Route, Body, Result, Schema } from "../types/ledger";
export const platform = ["/landlord", "/tenant", "/admin"].includes(
  location.pathname,
);
type PublicPath = Extract<Route, "trial" | `listing-public/${string}`>;
type LedgerPath = {
  [P in Route]: [Result<P>] extends [never]
    ? never
    : Result<P> extends Schema["Workspace"]
      ? P
      : never;
}[Route];
type SinglePath = Exclude<
  Route,
  | PublicPath
  | "device/report"
  | LedgerPath
  | "identity"
  | "download"
  | "proof"
  | "upload"
  | "logout"
>;
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}
async function checkResponse(r: Response) {
  if (r.ok) return;
  if (r.headers.get("content-type")?.includes("application/json")) {
    const problem: Schema["Problem"] = await r.json();
    throw new ApiError(
      r.status,
      problem.message + (r.status >= 500 ? " · " + problem.requestId : ""),
    );
  }
  throw new ApiError(r.status, await r.text());
}
export async function publicApi<P extends PublicPath>(
  path: P,
  body: Body<NoInfer<P>>,
): Promise<Result<P>> {
  const r = await fetch("/api/v2/" + path, {
    method: "POST",
    credentials: "omit",
    headers: { "X-Rent": "1", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  await checkResponse(r);
  return r.json();
}
export function api(path: "state"): Promise<Workspace>;
export function api(path: "logout"): Promise<void>;
export function api(path: "reset", body: { Name: string }): Promise<Workspace>;
export function api(
  path: `upload?id=${string}&name=${string}`,
  body: File,
): Promise<Workspace>;
export function api(
  path: `identity?id=${string}`,
  body: object,
  type: "single",
): Promise<string>;
export function api(
  path: `${"download" | "proof"}?id=${string}`,
  body: object,
  type: "blob",
): Promise<Blob>;
export function api<P extends Exclude<LedgerPath, "state" | "upload">>(
  path: P,
  body: Body<NoInfer<P>>,
): Promise<Workspace>;
export function api<P extends SinglePath>(
  path: P,
  body: Body<NoInfer<P>>,
  type: "single",
): Promise<Result<P>>;
export async function api(
  path: string,
  body: object = {},
  type = "json",
): Promise<unknown> {
  const headers: Record<string, string> = { "X-Rent": "1" };
  if (platform && db.value.OrganizationID)
    headers["X-Organization"] = db.value.OrganizationID;
  if (!(body instanceof File)) headers["Content-Type"] = "application/json";
  const r = await fetch((platform ? "/api/v2/" : "/api/") + path, {
    method: "POST",
    headers,
    body: body instanceof File ? body : JSON.stringify(body),
  });
  if (r.status === 401) db.value = emptySession();
  await checkResponse(r);
  if (type === "blob") return r.blob();
  if (path === "logout") {
    db.value = emptySession();
    return;
  }
  if (type === "single") return r.json();
  const raw: WorkspaceResponse = await r.json();
  const d = normalize(raw);
  if (path !== "preview") db.value = d;
  return d;
}
export async function guard(fn: () => Promise<unknown>) {
  if (busy.value) return;
  busy.value = true;
  try {
    await fn();
  } catch (e) {
    ElMessage.error(e instanceof Error ? e.message : "操作失败，请重试");
  } finally {
    busy.value = false;
  }
}
