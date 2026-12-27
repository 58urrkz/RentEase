// Compile-only contract tests. No HTTP calls run during the build.
import { api, publicApi } from "./src/api/client";
import type { Schema } from "./src/types/ledger";

function requests() {
  api("review", { ID: "id", Approve: false });
  api("admin/user", { ID: "id", Enabled: true }, "single");
  api("preview", { Op: "收款", Key: "key", Revision: 2, Amount: 300 });

  // @ts-expect-error An omitted decision must never imply rejection.
  api("review", { ID: "id" });
  // @ts-expect-error Disabling an organization requires an explicit boolean.
  api("admin/organization", { ID: "id", Enabled: null }, "single");
  // @ts-expect-error Financial writes must include the ledger revision.
  api("save", { Op: "收款", Amount: 300, Key: "key" });
  // @ts-expect-error The ledger stores cents as numbers.
  api("save", { Op: "收款", Amount: "300", Key: "key", Revision: 2 });
  // @ts-expect-error Payment submissions require a bill, amount and proof.
  api(
    "resident/submit",
    { Org: "o", Tenant: "t", Lease: "l", Kind: "缴费", Key: "key" },
    "single",
  );
  // @ts-expect-error No tenant account access through the public client.
  publicApi("resident/state", {});
}

function visibility(
  operator: Schema["OperatorState"],
  resident: Schema["ResidentState"],
) {
  if (operator.Role === "客服") {
    // @ts-expect-error Support users receive tickets only.
    operator.Commerce;
  }
  if (!("Current" in resident)) {
    // @ts-expect-error Unbound residents have no bills.
    resident.Bills;
  }
}
