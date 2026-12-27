import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
const base = process.env.URL || "http://127.0.0.1:8090";
function client() {
  let cookie = "";
  return async (path, data = {}, code = 200) => {
    const r = await fetch(base + "/api/" + path, {
      method: "POST",
      headers: { "X-Rent": "1", cookie },
      body: data instanceof Buffer ? data : JSON.stringify(data),
    });
    if (r.headers.get("set-cookie"))
      cookie = r.headers.get("set-cookie").split(";")[0];
    const txt = await r.text();
    assert.equal(r.status, code, path + " " + txt.slice(0, 80));
    return code === 200 && !path.startsWith("download") ? JSON.parse(txt) : txt;
  };
}
const admin = client(),
  guest = client(),
  staff = client(),
  Password = "ExampleRent2026";
let d = await admin("login", { Name: "演示房东", Password });
for (const [role, req] of [
  ["只读", guest],
  ["经办", staff],
]) {
  const Name = role + Date.now();
  const { Invite } = await admin("invite", { Name, Role: role });
  const g = await req("login", { Name, Password, Code: Invite });
  assert.equal(g.Me.Role, role);
  assert(!g.Members);
  if (role === "只读") {
    assert.equal(g.Tenants[0].Phone, "••••");
    await req("save", { Op: "房源" }, 422);
  } else
    await req(
      "save",
      { Key: randomUUID(), Op: "设置", Revision: g.Revision },
      422,
    );
  await req("identity?id=" + g.Tenants[0].ID, {}, 422);
  await req("download?id=x", {}, 422);
  if (role === "经办") {
    await admin("role", { Name, Role: "只读" });
    await req("state", {}, 401);
    assert.equal((await req("login", { Name, Password })).Me.Role, "只读");
    const second = client(),
      changed = Password + "changed";
    await second("login", { Name, Password });
    await second("reset", { Name }, 422);
    await req("password", { Current: "wrong", Password: changed }, 422);
    await req("password", { Current: Password, Password: changed });
    await req("state", {}, 401);
    await second("state", {}, 401);
    await req("login", { Name, Password }, 422);
    await req("login", { Name, Password: changed });
    const { Invite: Code } = await admin("reset", { Name });
    await req("state", {}, 401);
    await req("login", { Name, Password: changed }, 422);
    await req("login", { Name, Password, Code });
    await second("login", { Name, Password, Code }, 422);
  }
  await admin("remove", { Name });
  await req("state", {}, 401);
}
const file = Buffer.from("%PDF-1.4\n%test");
await admin("upload?id=missing&name=missing.pdf",file,422);
d = await admin("upload?id=" + d.Leases[0].ID + "&name=sample.pdf", file);
assert.equal(await admin("download?id=" + d.Files[0].ID), file.toString());
const save = async (a) =>
  (d = await admin("save", { Key: randomUUID(), Revision: d.Revision, ...a }));
const Building = "月结测试" + Date.now(),
  Room = {
    Building,
    No: "301",
    Floor: "3",
    Water: "3",
    Power: "1",
    Rent: 120000,
  };
const a = { Op: "房源", Key: randomUUID(), Room, Revision: d.Revision };
await Promise.all([save(a), save(a)]);
assert.equal(d.Rooms.filter((r) => r.Building === Building).length, 1);
await admin("save", { ...a, Key: randomUUID() }, 422);
const id = d.Rooms.at(-1).ID;
await save({
  Op: "入住",
  Lease: {
    Room: id,
    Start: "2026-01-01",
    End: "2026-02-01",
    Cycle: 1,
    Rent: 120000,
    Deposit: 100000,
  },
  People: [{ Name: "测试一", Card: "1234" }, { Name: "测试二" }],
});
const l = d.Leases.at(-1),
  Date1 = "2026-02-01";
await admin(
  "save",
  { Op: "归档", ID: id, Key: randomUUID(), Revision: d.Revision },
  422,
);
assert.equal(d.Tenants.at(-2).Card, "••••••");
const meter = {
  Op: "抄表",
  ID: l.ID,
  Date: Date1,
  Meter: { Water: 10000, Power: 50000 },
};
const batch = {
  Op: "批量处理",
  Key: randomUUID(),
  Revision: d.Revision,
  Rows: [meter],
};
await admin(
  "save",
  { ...batch, Rows: [meter, { ...meter, ID: "invalid" }] },
  422,
);
const preview = await admin("preview", batch);
assert.equal((await admin("state")).Meters.length, d.Meters.length);
await save(batch);
assert.equal(preview.Meters.length, d.Meters.length);
await save({
  Op: "公摊",
  ID: Building,
  Date: Date1,
  Target: l.Start,
  Mode: "用量",
  Room,
  Meter: { Water: 11000, Power: 52000 },
});
const bills = d.Bills.filter((b) => b.Lease === l.ID);
for (const b of bills)
  await save({
    Op: "收款",
    ID: b.ID,
    Amount: b.Lines.reduce((n, x) => n + x.Amount, 0),
    Date: Date1,
    Method: "微信",
  });
await save({
  Op: "退租",
  ID: l.ID,
  Date: Date1,
  Meter: { Water: 10000, Power: 50000 },
});
await save({ Op: "退押金", ID: l.ID, Date: Date1, Amount: 100000 });
assert.equal(
  d.Entries.filter((e) => e.Lease === l.ID).reduce((s, e) => s + e.Amount, 0),
  128500,
);
console.log(
  "role, password, recovery, revocation, file, concurrency, batch atomicity and one-month reconciliation passed",
);
await save({ Op: "归档", ID: id });
assert.equal(d.Rooms.at(-1).Archived, true);
await admin(
  "save",
  { Key: randomUUID(), Revision: d.Revision, Op: "报修", ID: id },
  422,
);
await save({ Op: "恢复", ID: id });
assert.equal(d.Rooms.at(-1).Archived, false);
console.log("archive and restore passed");
