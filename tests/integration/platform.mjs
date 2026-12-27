import assert from "node:assert/strict";
import { checkExchange } from "./contract.mjs";
import { randomUUID } from "node:crypto";
const url = process.env.URL || "http://127.0.0.1:8095";
const stamp = Date.now();
const Password = randomUUID();
const owner = "房东甲" + stamp,
  other = "房东乙" + stamp;
function client() {
  let cookie = "",
    org = "";
  async function request(path, data = {}, expected = 200, expectedOrg = org) {
    const get = data === null;
    const r = await fetch(url + "/api/v2/" + path, {
      method: get ? "GET" : "POST",
      headers: { cookie, "X-Rent": "1", "X-Organization": expectedOrg },
      body: get
        ? undefined
        : Buffer.isBuffer(data)
          ? data
          : JSON.stringify(data),
    });
    if (r.headers.has("set-cookie"))
      cookie = r.headers.get("set-cookie").split(";")[0];
    const text = await r.text();
    assert.equal(
      r.status,
      expected,
      path + " " + (r.ok ? "unexpected success" : text.slice(0, 150)),
    );
    const binary =
      r.ok && (path.startsWith("download") || path.startsWith("proof"));
    const out = binary ? text : JSON.parse(text);
    checkExchange(path, data, r, out);
    if (!r.ok || binary) return text;
    if (out.OrganizationID) org = out.OrganizationID;
    if (path === "switch") org = data.OrganizationID;
    return out;
  }
  return request;
}
const a = client(),
  b = client(),
  shared = client(),
  staff = client();
let d = await a("register", { Name: owner, Password, Organization: "甲公寓" });
let e = await b("register", { Name: other, Password, Organization: "乙公寓" });
const A = d.OrganizationID,
  B = e.OrganizationID;
assert.notEqual(A, B);
await a("state", {}, 409, B);
await b("switch", { OrganizationID: A }, 422);
await b("reset", { Name: owner }, 404);
const room = {
  Building: "测试",
  No: "301",
  Floor: "3",
  Water: "3",
  Power: "1",
  Rent: 90000,
};
const create = { Key: randomUUID(), Revision: 0, Op: "房源", Room: room };
await a("preview", create);
assert.equal((await a("state")).Revision, 0);
[d] = await Promise.all([a("save", create), a("save", create)]);
assert.equal(d.Rooms.length, 1);
await a("save", { ...create, Room: { ...room, No: "302" } }, 422);
e = await b("save", { ...create, OrganizationID: A });
assert.equal(e.Rooms.length, 1);
const id = d.Rooms[0].ID;
assert.notEqual(id, e.Rooms[0].ID);
await b("save", { Op: "归档", ID: id, Revision: 1, Key: randomUUID() }, 422);
d = await a("save", {
  Key: randomUUID(),
  Revision: 1,
  Op: "入住",
  Lease: {
    Room: id,
    Start: "2026-01-01",
    End: "2026-02-01",
    Cycle: 1,
    Rent: 90000,
    Deposit: 10000,
  },
  People: [{ Name: "模拟租客", Phone: "000000", Card: "test-card" }],
});
assert.equal(d.Bills[0].Lines[0].Amount, 90000);
assert.equal(d.Entries[0].Amount, 10000);
assert.equal(await a("identity?id=" + d.Tenants[0].ID), "test-card");
await b("identity?id=" + d.Tenants[0].ID, {}, 422);
const file = Buffer.from("%PDF-1.4\\n%test");
d = await a("upload?id=" + id + "&name=a.pdf", file);
const download = "download?id=" + d.Files[0].ID;
assert.equal(await a(download), file.toString());
await b(download, {}, 422);
await b("upload?id=" + id + "&name=b.pdf", file, 422);
assert.equal((await b("state")).Tenants, null);
let { Invite: Code } = await a("invite", { Name: other, Role: "只读" });
await shared("login", { Name: other, Password: "wrong-password", Code }, 422);
let viewer = await shared("login", { Name: other, Password, Code });
assert.equal(viewer.Organizations.length, 2);
assert.equal(viewer.Me.Role, "只读");
assert.equal(viewer.Tenants[0].Phone, "••••");
assert.equal((await shared("tenants", null)).Items[0].Phone, "••••");
assert.equal((await a("tenants", null)).Items[0].Card, "••••••");
assert.equal((await b("rooms?id=" + id, null)).Total, 0);
assert.equal((await a("rooms?page=2&size=1", null)).Items.length, 0);
await shared("logout", null, 405);
await a("bills?size=101", null, 422);
for (const table of ["rooms", "leases", "meters", "bills", "entries"]) {
  const result = await a(table, null);
  assert.equal(result.Total, 1);
  assert.equal(result.Versions[0], 1);
}
assert(!viewer.Files && !viewer.Logs);
await shared("save", create, 422);
await shared(download, {}, 422);
await shared("role", { Name: owner, Role: "只读" }, 422);
await client()("login", { Name: other, Password, Code }, 422);
await shared("switch", { OrganizationID: B });
await shared("state", {}, 409, A);
assert.equal((await shared("state")).Me.Role, "管理员");
await shared("switch", { OrganizationID: A });
await a("role", { Name: other, Role: "经办" });
await shared("state", {}, 401);
assert.equal((await b("state")).OrganizationID, B);
await shared("login", { Name: other, Password, OrganizationID: A });
await shared(
  "save",
  { Op: "设置", Key: randomUUID(), Revision: d.Revision },
  422,
);
await a("remove", { Name: other });
await shared("state", {}, 401);
assert.equal((await b("state")).OrganizationID, B);
let Name = "管家" + stamp;
({ Invite: Code } = await a("invite", { Name, Role: "经办" }));
assert.equal((await staff("login", { Name, Code, Password })).Me.Role, "经办");
const staffCode = (await staff("recovery-code", { Current: Password }))
  .Recovery;
await staff("password", { Current: Password, Password: randomUUID() });
await client()(
  "recover",
  { Name, Recovery: staffCode, Password: randomUUID() },
  422,
);
await staff("state", {}, 401);
const renter = client();
const lease = d.Leases[0],
  tenant = d.Tenants[0];
const binding = { Lease: lease.ID, Tenant: tenant.ID };
await b("resident-invite", binding, 422);
const residentCode = (await a("resident-invite", binding)).Invite;
const login = { Name: "住户" + stamp, Password, Code: residentCode };
const home = await renter("resident/login", login);
assert.equal(home.Bills[0].Due, 90000);
assert.equal(home.Meters.length, 1);
assert(!home.Tenants && !home.Files && !home.Logs && !home.Entries);
await client()("resident/login", login, 422);
const residentRecovery = (
  await renter("resident/recovery-code", { Current: Password })
).Recovery;
const newResident = { Name: login.Name, Password: randomUUID() };
await client()(
  "recover",
  { Name: owner, Recovery: residentRecovery, Password: randomUUID() },
  422,
);
await client()("resident/recover", {
  ...newResident,
  Recovery: residentRecovery,
});
await renter("resident/state", {}, 401);
await client()("resident/login", { Name: login.Name, Password }, 422);
assert.equal((await renter("resident/login", newResident)).Bills[0].Due, 90000);
await client()(
  "resident/recover",
  { ...newResident, Password: randomUUID(), Recovery: residentRecovery },
  422,
);
await renter("resident/state", { ...home.Current, Org: B }, 422);
await renter(
  "resident/submit",
  {
    ...home.Current,
    Kind: "缴费",
    Bill: "other",
    Proof: file.toString("base64"),
    Amount: 500,
    Key: randomUUID(),
  },
  422,
);
const sent = await renter("resident/submit", {
  ...home.Current,
  Kind: "缴费",
  Bill: d.Bills[0].ID,
  Proof: file.toString("base64"),
  Amount: 30000,
  Key: randomUUID(),
});
const ID = sent.Requests[0].ID;
assert.equal(sent.Bills[0].Due, 90000);
await a("review", { ID }, 422);
await a("review", { ID, Approve: null }, 422);
assert.equal(
  (await a("state")).Requests.find((r) => r.ID === ID).Status,
  "待处理",
);
await b("review", { ID, Approve: true }, 422);
await b("proof?id=" + ID, {}, 422);
assert.equal(await a("proof?id=" + ID), file.toString());
const approve = () => a("review", { ID, Approve: true, Reply: "已收到" });
await Promise.all([approve(), approve()]);
const paid = await a("state");
assert.equal(paid.Entries.filter((x) => x.Kind === "收款").length, 1);
assert.equal((await renter("resident/state")).Bills[0].Due, 60000);
for (const Kind of ["报修", "续租", "退租"]) {
  const req = await renter("resident/submit", {
    ...home.Current,
    Kind,
    Note: "演示申请",
    Key: randomUUID(),
  });
  const r = req.Requests.find((x) => x.Kind === Kind);
  const result = await a("review", {
    ID: r.ID,
    Approve: Kind !== "退租",
    Reply: "处理完成",
  });
  assert.equal(result.Repairs.length, 1);
  if (Kind === "退租")
    assert.equal(result.Requests.find((x) => x.ID === r.ID).Status, "已拒绝");
  assert.equal(result.Leases[0].Closed, "");
}
const beforeExit = await a("state");
const repairPath = "repairs?size=1&id=" + beforeExit.Repairs[0].ID;
const repairPage = await a(repairPath, null);
assert.equal(repairPage.Total, 1);
assert.equal(repairPage.Revision, beforeExit.Revision);
assert.deepEqual(repairPage.Items, beforeExit.Repairs);
assert.deepEqual(repairPage.Versions, [1]);
const unrelated = await b(repairPath, null);
assert.equal(unrelated.Total, 0);
assert.deepEqual(unrelated.Items, []);
assert.deepEqual(unrelated.Versions, []);
const afterExit = await a("save", {
  Op: "退租",
  ID: lease.ID,
  Date: lease.End,
  Key: randomUUID(),
  Revision: beforeExit.Revision,
});
await a("save", {
  Op: "入住",
  Key: randomUUID(),
  Revision: afterExit.Revision,
  Lease: {
    Room: id,
    Start: lease.End,
    End: "2026-03-01",
    Rent: 123400,
    Cycle: 1,
  },
  People: [{ Name: "下一位租客" }],
  Meter: { Water: 99999, Power: 88888 },
});
const history = await renter("resident/state");
assert.equal(history.Closed, lease.End);
assert.equal(history.Bills.length, 1);
assert(!history.Meters.some((m) => m.Water === 99999));
await renter(
  "resident/submit",
  { ...home.Current, Kind: "报修", Note: "已退租", Key: randomUUID() },
  422,
);
await a("unlink", binding);
assert.deepEqual((await renter("resident/state")).Links, []);
await renter(
  "resident/submit",
  { ...home.Current, Kind: "报修", Note: "已解绑", Key: randomUUID() },
  422,
);
await a("recovery-code", { Current: randomUUID() }, 422);
const old = (await a("recovery-code", { Current: Password })).Recovery;
const Recovery = (await a("recovery-code", { Current: Password })).Recovery;
assert.match(Recovery, /^[0-9a-f]{64}$/);
const reset = { Name: owner, Recovery, Password: randomUUID() };
await client()("recover", { ...reset, Recovery: old }, 422);
await client()("recover", { ...reset, Password }, 422);
const attempts = await Promise.all(
  [1, 2].map(() =>
    fetch(url + "/api/v2/recover", {
      method: "POST",
      headers: { "X-Rent": "1" },
      body: JSON.stringify(reset),
    }),
  ),
);
assert.deepEqual(attempts.map((x) => x.status).sort(), [200, 422]);
for (const response of attempts)
  checkExchange("recover", reset, response, await response.json());
await a("state", {}, 401);
await client()("login", { Name: owner, Password }, 422);
assert.equal(
  (await client()("login", { Name: owner, Password: reset.Password }))
    .OrganizationID,
  A,
);
const close = { Current: reset.Password, Confirm: "注销账号" };
const prior = await a("login", { Name: owner, Password: reset.Password });
await a("close", close, 422);
const successor = client(),
  nextName = "接管" + stamp;
const invite = (await a("invite", { Name: nextName, Role: "只读" })).Invite;
const transfer = {
  Current: reset.Password,
  Confirm: "转交管理员",
  Name: nextName,
};
await a("transfer", transfer, 422);
await successor("login", { Name: nextName, Password, Code: invite });
await successor(
  "transfer",
  { ...transfer, Current: Password, Name: owner },
  422,
);
await a("transfer", transfer);
await a("state", {}, 401);
await successor("state", {}, 401);
assert.equal(
  (await a("login", { Name: owner, Password: reset.Password })).Me.Role,
  "经办",
);
assert.equal(
  (await successor("login", { Name: nextName, Password })).Me.Role,
  "管理员",
);
const survivor = client();
await survivor("login", { Name: owner, Password: reset.Password });
const revoke = (await a("recovery-code", { Current: reset.Password })).Recovery;
await a("close", { ...close, Current: randomUUID() }, 422);
await a("close", { ...close, Confirm: "" }, 422);
await a("close", close);
await survivor("state", {}, 401);
await a("login", { Name: owner, Password: reset.Password }, 422);
await a("recover", { Name: owner, Password, Recovery: revoke }, 422);
const kept = await successor("state");
assert.equal(kept.Bills.length, prior.Bills.length);
assert(!kept.Members.some((x) => x.Name === owner));
const active = kept.Leases.find((x) => !x.Closed);
const nextTenant = kept.Tenants.find((t) => t.Name === "下一位租客");
const newBinding = { Lease: active.ID, Tenant: nextTenant.ID };
const link = (await successor("resident-invite", newBinding)).Invite;
await renter("resident/login", { ...newResident, Code: link });
const secondResident = client();
await secondResident("resident/login", newResident);
await renter("resident/close", {
  Current: newResident.Password,
  Confirm: "注销账号",
});
await secondResident("resident/state", {}, 401);
await renter("resident/login", newResident, 422);
const preserved = await successor("state");
assert.equal(preserved.Leases.find((x) => x.ID === active.ID).Closed, "");
assert.equal(preserved.Requests.length, kept.Requests.length);
assert((await successor("resident-invite", newBinding)).Invite);
console.log(
  "admin transfer, closure, unbinding, session revocation and ledger preservation passed",
);
console.log(
  "owner and resident recovery, concurrent use, rotation and session invalidation passed",
);
console.log(
  "resident binding, scoped history, proof, concurrent review, applications and unlink passed",
);
console.log(
  "organization isolation, concurrent saves, ledger, files, role changes, switching, invitation and revocation passed",
);
