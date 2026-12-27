import { ref, computed } from "vue";
import type { Schema } from "../types/ledger";

type Wire = Schema["Workspace"];
// The family API returns the shared ledger and omits platform-only fields.
type Shared =
  | "Me"
  | "Revision"
  | "Settings"
  | "Invite"
  | "Rooms"
  | "Tenants"
  | "Leases"
  | "Bills"
  | "Entries"
  | "Meters"
  | "Repairs"
  | "Members"
  | "Files"
  | "Logs";
export type WorkspaceResponse = Pick<Wire, Shared> &
  Partial<Omit<Wire, Shared>>;
export function normalize(raw: WorkspaceResponse) {
  return {
    ...raw,
    Rooms: raw.Rooms ?? [],
    Tenants: raw.Tenants ?? [],
    Leases: raw.Leases ?? [],
    Bills: raw.Bills ?? [],
    Entries: raw.Entries ?? [],
    Meters: raw.Meters ?? [],
    Repairs: raw.Repairs ?? [],
    Members: raw.Members ?? [],
    Files: raw.Files ?? [],
    Logs: raw.Logs ?? [],
  };
}
export type Workspace = ReturnType<typeof normalize>;
export function emptySession(): Omit<Workspace, "Me"> & {
  Me?: Schema["Member"];
} {
  return {
    Revision: 0,
    Invite: "",
    Settings: { Owner: "", Alerts: "", Templates: "" },
    Rooms: [],
    Tenants: [],
    Leases: [],
    Bills: [],
    Entries: [],
    Meters: [],
    Repairs: [],
    Members: [],
    Files: [],
    Logs: [],
  };
}
export const db = ref(emptySession()),
  busy = ref(false);
export const admin = computed(() => db.value.Me?.Role === "管理员"),
  write = computed(() => !!db.value.Me && db.value.Me.Role !== "只读");
